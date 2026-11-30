package canvas

import (
	"context"
	"testing"

	"rewritetest/internal/lms/internal/provider"
)

func TestResolveFileReferencesResolvesSupportedCanvasFileURLs(t *testing.T) {
	p := &Canvas{}
	refs := []provider.Reference{
		{
			ContentExternalID: "page:welcome",
			Kind:              "link",
			TagName:           "a",
			Attribute:         "href",
			Value:             "https://canvas.example/files/34",
			XPath:             "/html[1]/body[1]/a[1]",
		},
		{
			ContentExternalID: "page:welcome",
			Kind:              "iframe",
			TagName:           "iframe",
			Attribute:         "src",
			Value:             "https://canvas.example/files/35?download=1",
			XPath:             "/html[1]/body[1]/iframe[1]",
		},
	}
	files := []provider.File{
		{
			ExternalID:   "file:34",
			ExternalData: map[string]any{"file_id": int64(34)},
		},
		{
			ExternalID:   "file:35",
			ExternalData: map[string]any{"file_id": int64(35)},
		},
	}

	resolved, err := p.ResolveFileReferences(context.Background(), provider.Course{}, refs, files)
	if err != nil {
		t.Fatalf("ResolveFileReferences returned error: %v", err)
	}

	if len(resolved) != 2 {
		t.Fatalf("expected two resolved references, got %d", len(resolved))
	}
	if resolved[0].ContentExternalID != "page:welcome" || resolved[0].FileExternalID != "file:34" {
		t.Fatalf("unexpected first resolved reference: %+v", resolved[0])
	}
	if resolved[1].ContentExternalID != "page:welcome" || resolved[1].FileExternalID != "file:35" {
		t.Fatalf("unexpected second resolved reference: %+v", resolved[1])
	}
}

func TestResolveFileReferencesKeepsDistinctInstancesAndDropsDuplicateLocations(t *testing.T) {
	p := &Canvas{}
	refs := []provider.Reference{
		{ContentExternalID: "page:welcome", Value: "https://canvas.example/files/34", XPath: "/html/body/a[1]"},
		{ContentExternalID: "page:welcome", Value: "https://canvas.example/files/34", XPath: "/html/body/a[1]"},
		{ContentExternalID: "page:welcome", Value: "https://canvas.example/files/34", XPath: "/html/body/a[2]"},
		{ContentExternalID: "page:welcome", Value: "https://canvas.example/files/999", XPath: "/html/body/a[3]"},
		{ContentExternalID: "page:welcome", Value: "https://canvas.example/courses/1", XPath: "/html/body/a[4]"},
	}
	files := []provider.File{{
		ExternalID:   "file:34",
		ExternalData: map[string]any{"file_id": int64(34)},
	}}

	resolved, err := p.ResolveFileReferences(context.Background(), provider.Course{}, refs, files)
	if err != nil {
		t.Fatalf("ResolveFileReferences returned error: %v", err)
	}

	if len(resolved) != 2 {
		t.Fatalf("expected two known file instances, got %+v", resolved)
	}
	if resolved[0].FileExternalID != "file:34" || resolved[0].XPath != "/html/body/a[1]" {
		t.Fatalf("unexpected first resolved instance: %+v", resolved[0])
	}
	if resolved[1].FileExternalID != "file:34" || resolved[1].XPath != "/html/body/a[2]" {
		t.Fatalf("unexpected second resolved instance: %+v", resolved[1])
	}
}
