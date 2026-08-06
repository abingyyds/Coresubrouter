package helper

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/logger"
	"github.com/abingyyds/Coresubrouter/model"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/setting/operation_setting"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/bytedance/gopkg/util/gopool"

	"github.com/gin-gonic/gin"
)

const (
	InitialScannerBufferSize             = 64 << 10 // 64KB (64*1024)
	DefaultMaxScannerBufferSize          = 64 << 20 // 64MB (64*1024*1024) default SSE buffer size
	DefaultPingInterval                  = 10 * time.Second
	qicunshangResponsesFirstEventTimeout = 45 * time.Second
	streamWriteTimeout                   = 30 * time.Second
)

func normalizeSSEDataLine(line string) string {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "data:") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
	}
	return line
}

func isSSEDoneLine(line string) bool {
	return normalizeSSEDataLine(line) == "[DONE]"
}

func getScannerBufferSize() int {
	if constant.StreamScannerMaxBufferMB > 0 {
		return constant.StreamScannerMaxBufferMB << 20
	}
	return DefaultMaxScannerBufferSize
}

func NewStreamScanner(reader io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, InitialScannerBufferSize), getScannerBufferSize())
	return scanner
}

// ExtendWriteDeadline bounds a single stream write for real network writers.
// It is a no-op for test recorders and other writers without deadline support.
func ExtendWriteDeadline(c *gin.Context) {
	if c == nil || c.Writer == nil {
		return
	}
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(streamWriteTimeout))
}

func usesResponsesRequest(info *relaycommon.RelayInfo) bool {
	if info == nil {
		return false
	}
	requestPath := info.RequestURLPath
	if idx := strings.IndexByte(requestPath, '?'); idx >= 0 {
		requestPath = requestPath[:idx]
	}
	if strings.HasPrefix(requestPath, "/v1/responses") {
		return true
	}
	for _, format := range info.RequestConversionChain {
		if format == types.RelayFormatOpenAIResponses || format == types.RelayFormatOpenAIResponsesCompaction {
			return true
		}
	}
	return false
}

func shouldUseAggressiveFirstEventTimeout(c *gin.Context, info *relaycommon.RelayInfo) bool {
	if !usesResponsesRequest(info) {
		return false
	}
	providerGroup := ""
	if info != nil {
		providerGroup = strings.TrimSpace(info.UsingGroup)
	}
	if providerGroup == "" && c != nil {
		providerGroup = strings.TrimSpace(common.GetContextKeyString(c, constant.ContextKeyAutoGroup))
	}
	providerSlug, ok := model.MarketGroupProviderSlug(providerGroup)
	return ok && providerSlug == "qicunshang"
}

func getInitialResponseTimeout(c *gin.Context, info *relaycommon.RelayInfo) time.Duration {
	timeout := time.Duration(common.DefaultStreamRelayFirstEventTimeout) * time.Second
	if common.StreamRelayFirstEventTimeout > 0 {
		timeout = time.Duration(common.StreamRelayFirstEventTimeout) * time.Second
	}
	// An explicit deployment override must win over provider-specific fallback
	// tuning. This lets Railway operators allow slow reasoning streams without
	// removing the conservative default used for a historically hanging provider.
	if raw, configured := os.LookupEnv("STREAM_RELAY_FIRST_EVENT_TIMEOUT"); configured && strings.TrimSpace(raw) != "" {
		return timeout
	}
	if shouldUseAggressiveFirstEventTimeout(c, info) &&
		(timeout <= 0 || timeout > qicunshangResponsesFirstEventTimeout) {
		return qicunshangResponsesFirstEventTimeout
	}
	return timeout
}

func markStreamClientDisconnectedIfRequestDone(c *gin.Context, info *relaycommon.RelayInfo) bool {
	if c == nil || c.Request == nil || c.Request.Context().Err() == nil {
		return false
	}
	if info != nil {
		info.StreamClientDisconnected = true
	}
	return true
}

func resetTickerIfPositive(ticker *time.Ticker, timeout time.Duration) {
	if ticker == nil || timeout <= 0 {
		return
	}
	ticker.Reset(timeout)
}

func StreamScannerHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, dataHandler func(data string) bool) {

	if resp == nil || dataHandler == nil {
		return
	}

	streamingTimeout := time.Duration(constant.StreamingTimeout) * time.Second
	initialResponseTimeout := getInitialResponseTimeout(c, info)
	if info != nil {
		info.StreamTimedOut = false
		info.StreamFirstEventTimedOut = false
		info.StreamClientDisconnected = false
		info.StreamCompleted = false
		info.StreamBillableUsage = false
		info.StreamSawDone = false
		info.StreamUpstreamError = nil
	}

	var (
		stopSignal = make(chan struct{})
		stopOnce   sync.Once
		scanner    = NewStreamScanner(resp.Body)
		ticker     = time.NewTicker(initialResponseTimeout)
		pingTicker *time.Ticker
		writeMutex sync.Mutex     // Mutex to protect concurrent writes
		stateMutex sync.Mutex     // Mutex to protect RelayInfo stream state
		wg         sync.WaitGroup // 用于等待所有 goroutine 退出
	)
	signalStop := func() {
		stopOnce.Do(func() {
			close(stopSignal)
		})
	}
	var responsePollutionWindow string

	disablePing := info != nil && info.DisablePing
	pingEnabled := operation_setting.IsStreamKeepAliveEnabled(disablePing)
	pingInterval := operation_setting.GetStreamPingInterval()

	if pingEnabled {
		pingTicker = time.NewTicker(pingInterval)
	}

	if common.DebugEnabled {
		// print timeout and ping interval for debugging
		println("relay timeout seconds:", common.RelayTimeout)
		println("relay max idle conns:", common.RelayMaxIdleConns)
		println("relay max idle conns per host:", common.RelayMaxIdleConnsPerHost)
		println("streaming timeout seconds:", int64(streamingTimeout.Seconds()))
		println("ping interval seconds:", int64(pingInterval.Seconds()))
	}

	// 改进资源清理，确保所有 goroutine 正确退出
	defer func() {
		signalStop()
		ticker.Stop()
		if pingTicker != nil {
			pingTicker.Stop()
		}
		// Closing the body unblocks scanner.Scan on timeout or client cancel.
		if resp.Body != nil {
			_ = resp.Body.Close()
		}

		// 等待所有 goroutine 退出，最多等待5秒
		done := make(chan struct{})
		gopool.Go(func() {
			wg.Wait()
			close(done)
		})

		select {
		case <-done:
		case <-time.After(5 * time.Second):
			logger.LogError(c, "timeout waiting for goroutines to exit")
		}
	}()

	scanner.Split(bufio.ScanLines)
	SetEventStreamHeaders(c)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle ping data sending with improved error handling
	if pingEnabled && pingTicker != nil {
		wg.Add(1)
		gopool.Go(func() {
			defer func() {
				wg.Done()
				if r := recover(); r != nil {
					logger.LogError(c, fmt.Sprintf("ping goroutine panic: %v", r))
					signalStop()
				}
				if common.DebugEnabled {
					println("ping goroutine exited")
				}
			}()

			for {
				select {
				case <-pingTicker.C:
					err := func() error {
						writeMutex.Lock()
						defer writeMutex.Unlock()
						ExtendWriteDeadline(c)
						return PingData(c)
					}()
					if err != nil {
						logger.LogError(c, "ping data error: "+err.Error())
						stateMutex.Lock()
						if info != nil {
							info.StreamClientDisconnected = true
						}
						stateMutex.Unlock()
						signalStop()
						return
					}
					if common.DebugEnabled {
						println("ping data sent")
					}
				case <-ctx.Done():
					return
				case <-stopSignal:
					return
				case <-c.Request.Context().Done():
					// 监听客户端断开连接
					return
				}
			}
		})
	}

	// Scanner goroutine with improved error handling
	wg.Add(1)
	gopool.Go(func() {
		defer func() {
			wg.Done()
			if r := recover(); r != nil {
				logger.LogError(c, fmt.Sprintf("scanner goroutine panic: %v", r))
			}
			signalStop()
			if common.DebugEnabled {
				println("scanner goroutine exited")
			}
		}()

		for scanner.Scan() {
			// 检查是否需要停止
			select {
			case <-stopSignal:
				return
			case <-ctx.Done():
				return
			case <-c.Request.Context().Done():
				return
			default:
			}

			data := strings.TrimSpace(scanner.Text())
			if common.DebugEnabled {
				println(data)
			}

			if data == "" {
				continue
			}
			if isSSEDoneLine(data) {
				stateMutex.Lock()
				if info != nil {
					info.StreamSawDone = true
					info.StreamCompleted = true
				}
				stateMutex.Unlock()
				resetTickerIfPositive(ticker, streamingTimeout)
				if common.DebugEnabled {
					println("received [DONE], stopping scanner")
				}
				return
			}
			if !strings.HasPrefix(data, "data:") {
				continue
			}
			data = normalizeSSEDataLine(data)
			if data == "" {
				continue
			}

			responsePollutionWindow = service.AppendResponsePollutionScanWindow(
				responsePollutionWindow,
				service.ResponsePollutionScanText(common.StringToByteSlice(data)),
			)
			if ok, matches := service.CheckResponsePollutionText(responsePollutionWindow); ok {
				service.MarkResponsePollutionDetected(c, matches)
				stateMutex.Lock()
				if info != nil {
					info.StreamUpstreamError = service.NewResponsePollutionError(matches, http.StatusBadGateway)
				}
				stateMutex.Unlock()
				logger.LogWarn(c, fmt.Sprintf("upstream response pollution detected: %s", strings.Join(matches, ", ")))
				return
			}

			resetTickerIfPositive(ticker, streamingTimeout)
			success := func() bool {
				writeMutex.Lock()
				defer writeMutex.Unlock()
				stateMutex.Lock()
				defer stateMutex.Unlock()
				if info != nil {
					info.SetFirstResponseTime()
					info.ReceivedResponseCount++
				}
				ExtendWriteDeadline(c)
				return dataHandler(data)
			}()
			if !success {
				return
			}
		}

		if err := scanner.Err(); err != nil {
			if err != io.EOF {
				logger.LogError(c, "scanner error: "+err.Error())
				stateMutex.Lock()
				if info != nil {
					info.StreamUpstreamError = err
				}
				stateMutex.Unlock()
			}
		}
	})

	// 主循环等待完成或超时
	select {
	case <-ticker.C:
		// 超时处理逻辑
		stateMutex.Lock()
		firstEventTimedOut := false
		if info != nil {
			info.StreamTimedOut = true
			if info.ReceivedResponseCount == 0 {
				info.StreamFirstEventTimedOut = true
				firstEventTimedOut = true
			}
		}
		stateMutex.Unlock()
		if firstEventTimedOut {
			logger.LogError(c, "first event timeout")
		} else {
			logger.LogError(c, "streaming timeout")
		}
	case <-stopSignal:
		// 正常结束
		stateMutex.Lock()
		clientDisconnected := markStreamClientDisconnectedIfRequestDone(c, info)
		stateMutex.Unlock()
		if clientDisconnected {
			logger.LogInfo(c, "client disconnected")
		} else {
			logger.LogInfo(c, "streaming finished")
		}
	case <-c.Request.Context().Done():
		// 客户端断开连接
		stateMutex.Lock()
		markStreamClientDisconnectedIfRequestDone(c, info)
		stateMutex.Unlock()
		logger.LogInfo(c, "client disconnected")
	}
}
