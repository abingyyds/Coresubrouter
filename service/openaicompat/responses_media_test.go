package openaicompat

import (
	"strings"
	"testing"
)

func TestExtractVideoMarkdownFromResponsesJSON(t *testing.T) {
	raw := []byte(`{
		"id":"resp_123",
		"output":[
			{
				"type":"message",
				"content":[
					{
						"type":"output_text",
						"text":"视频已生成"
					},
					{
						"type":"output_video",
						"video_url":{
							"url":"https://example.com/generated/video.mp4?token=123"
						}
					}
				]
			}
		]
	}`)

	got := ExtractVideoMarkdownFromResponsesJSON(raw)
	if got == "" {
		t.Fatal("expected non-empty markdown")
	}
	if !strings.Contains(got, "[在线播放](/v1/videos/link?token=") {
		t.Fatalf("expected tokenized play link, got %q", got)
	}
	if !strings.Contains(got, "[下载原画](/v1/videos/link?token=") {
		t.Fatalf("expected tokenized download link, got %q", got)
	}
}

func TestExtractVideoMarkdownFromResponsesEventJSON(t *testing.T) {
	raw := []byte(`{
		"type":"response.completed",
		"response":{
			"output":[
				{
					"type":"message",
					"content":[
						{
							"type":"output_video",
							"url":"/v1/videos/task_abc/content"
						}
					]
				}
			]
		}
	}`)

	got := ExtractVideoMarkdownFromResponsesEventJSON(raw)
	want := "[在线播放](/v1/videos/task_abc/content)\n\n[下载原画](/v1/videos/task_abc/content?download=1)"
	if got != want {
		t.Fatalf("unexpected markdown: got %q want %q", got, want)
	}
}
