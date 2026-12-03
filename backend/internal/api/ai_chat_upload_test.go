package api

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func makeAIChatUploadRequest(t *testing.T, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("message", "Giải thích nội dung tài liệu này"); err != nil {
		t.Fatalf("write message field: %v", err)
	}
	if err := writer.WriteField("conversationId", "f80a40e5-03f1-4e88-9a65-e218ef8f2626"); err != nil {
		t.Fatalf("write conversation field: %v", err)
	}
	file, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create upload field: %v", err)
	}
	if _, err := file.Write(content); err != nil {
		t.Fatalf("write upload content: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/ai/chat", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func makeAIChatTestDocx(t *testing.T) []byte {
	t.Helper()
	var body bytes.Buffer
	writer := zip.NewWriter(&body)
	document, err := writer.Create("word/document.xml")
	if err != nil {
		t.Fatalf("create document XML: %v", err)
	}
	const xml = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Nội dung mẫu</w:t></w:r></w:p></w:body></w:document>`
	if _, err := io.WriteString(document, xml); err != nil {
		t.Fatalf("write document XML: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close docx zip: %v", err)
	}
	return body.Bytes()
}

func TestParseAIChatMultipartPDF(t *testing.T) {
	pdf := []byte("%PDF-1.4 sample")
	recorder := httptest.NewRecorder()
	req := makeAIChatUploadRequest(t, "lesson.pdf", pdf)

	got, text, encodedPDF, filename, ok := parseAIChatMultipart(recorder, req)
	if !ok {
		t.Fatalf("expected PDF upload to parse, response: %s", recorder.Body.String())
	}
	if got.Message != "Giải thích nội dung tài liệu này" || got.ConversationID == nil {
		t.Fatalf("unexpected chat fields: %+v", got)
	}
	if text != "" || encodedPDF != base64.StdEncoding.EncodeToString(pdf) || filename != "lesson.pdf" {
		t.Fatalf("unexpected PDF data: text=%q filename=%q", text, filename)
	}
}

func TestParseAIChatMultipartDOCX(t *testing.T) {
	recorder := httptest.NewRecorder()
	req := makeAIChatUploadRequest(t, "lesson.docx", makeAIChatTestDocx(t))

	_, text, encodedPDF, filename, ok := parseAIChatMultipart(recorder, req)
	if !ok {
		t.Fatalf("expected DOCX upload to parse, response: %s", recorder.Body.String())
	}
	if !strings.Contains(text, "Nội dung mẫu") || encodedPDF != "" || filename != "lesson.docx" {
		t.Fatalf("unexpected DOCX data: text=%q filename=%q", text, filename)
	}
}

func TestParseAIChatMultipartRejectsUnsupportedFile(t *testing.T) {
	recorder := httptest.NewRecorder()
	req := makeAIChatUploadRequest(t, "lesson.txt", []byte("not supported"))

	_, _, _, _, ok := parseAIChatMultipart(recorder, req)
	if ok {
		t.Fatal("expected unsupported file to be rejected")
	}
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
	}
}
