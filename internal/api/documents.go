package api

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // registers the decoder
	"image/jpeg"
	_ "image/png" // registers the decoder
	"io"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"golang.org/x/image/draw"
)

const (
	// DocumentBucket is where documents are stored.
	DocumentBucket = "documents"
	maxFileSize    = 25 << 20
	maxStoredText  = 1 << 20
	maxPixels      = 50_000_000
	thumbnailSize  = 320
	linkLifetime   = 15 * time.Minute
	processTimeout = 2 * time.Minute
)

// FileStore keeps the content of documents.
type FileStore interface {
	Upload(ctx context.Context, bucket, key string, data []byte, contentType string) error
	Download(ctx context.Context, bucket, key string) ([]byte, error)
	Delete(ctx context.Context, bucket, key string) error
}

// Document describes an uploaded file.
type Document struct {
	ID           uuid.UUID `json:"id" bson:"_id"`
	TenantID     uuid.UUID `json:"tenantId" bson:"tenantId"`
	Name         string    `json:"name" bson:"name"`
	OriginalName string    `json:"originalName" bson:"originalName"`
	Description  string    `json:"description" bson:"description"`
	Type         string    `json:"type" bson:"type"`
	Status       string    `json:"status" bson:"status"` // processing, processed or failed
	MimeType     string    `json:"mimeType" bson:"mimeType"`
	Size         int       `json:"size" bson:"size"`
	Checksum     string    `json:"checksum" bson:"checksum"`
	HasThumbnail bool      `json:"-" bson:"hasThumbnail"`
	Text         string    `json:"-" bson:"text"`
	Confidence   float64   `json:"-" bson:"confidence"`
	Note         string    `json:"processingNote" bson:"processingNote"`
	EntityType   string    `json:"entityType" bson:"entityType"`
	EntityID     string    `json:"entityId" bson:"entityId"`
	Tags         []string  `json:"tags" bson:"tags"`
	UploadedBy   string    `json:"uploadedBy" bson:"uploadedBy"`
	CreatedAt    time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt" bson:"updatedAt"`
}

type documentView struct {
	Document
	URL          string  `json:"url"`
	ThumbnailURL *string `json:"thumbnailUrl"`
	OCRText      *string `json:"ocrText"`
	Confidence   float64 `json:"ocrConfidence"`
}

var documentTypes = []string{"invoice", "contract", "receipt", "report", "image", "other"}

// Types that can be uploaded. The type is detected from the content, not taken from the
// browser. HTML and SVG are left out because they can contain scripts.
var uploadTypes = []string{"application/pdf", "image/jpeg", "image/png", "image/gif", "text/plain", "text/csv", "application/zip",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation"}

// RegisterDocuments adds the document endpoints.
func (a *API) RegisterDocuments(rt *httpapi.Router) {
	documents := base + "/documents"
	rt.Handle("GET "+documents, "document:read", a.listDocuments)
	rt.Handle("POST "+documents, "document:write", a.uploadDocument)
	rt.Handle("GET "+documents+"/search", "document:read", a.listDocuments)
	rt.Handle("GET "+documents+"/{id}", "document:read", a.getDocument)
	rt.Handle("PATCH "+documents+"/{id}", "document:write", a.updateDocument)
	rt.Handle("DELETE "+documents+"/{id}", "document:delete", a.deleteDocument)
	rt.Handle("GET "+documents+"/{id}/url", "document:read", a.documentLink)
	rt.Handle("POST "+documents+"/{id}/link", "document:write", a.updateDocument)
	rt.Handle("GET "+documents+"/{id}/ocr", "document:read", a.documentText)
	rt.Handle("POST "+documents+"/{id}/reprocess", "document:write", a.reprocessDocument)
	rt.HandleRaw("GET "+documents+"/{id}/content", http.HandlerFunc(a.serveDocument)) // checks a signed link
}

// signLink signs access to one file until a moment. Browsers cannot send a token when
// they load an image or open a download, so the link itself carries the permission.
func (a *API) signLink(tenantID, id, kind, expires string) string {
	mac := hmac.New(sha256.New, a.linkKey)
	mac.Write([]byte(strings.Join([]string{"document-link", tenantID, id, kind, expires}, "|")))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *API) link(doc *Document, kind string) string {
	tenantID, id := doc.TenantID.String(), doc.ID.String()
	expires := strconv.FormatInt(time.Now().Add(linkLifetime).Unix(), 10)
	return fmt.Sprintf("%s/documents/%s/content?tenant=%s&kind=%s&expires=%s&signature=%s", base, id, tenantID, kind, expires, a.signLink(tenantID, id, kind, expires))
}

func (a *API) documentView(doc Document) documentView {
	view := documentView{Document: doc, URL: a.link(&doc, "file"), Confidence: doc.Confidence}
	if doc.HasThumbnail {
		thumbnail := a.link(&doc, "thumbnail")
		view.ThumbnailURL = &thumbnail
	}
	if doc.Text != "" {
		view.OCRText = &doc.Text
	}
	return view
}

func (a *API) listDocuments(r *httpapi.Request) (interface{}, error) {
	filter := repository.SearchFilter(cmp.Or(r.Query("q"), r.Query("search")), "name", "originalName", "description", "tags", "text")
	for _, field := range []string{"type", "status", "entityType", "entityId", "uploadedBy"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	if tags := r.Query("tags"); tags != "" {
		filter["tags"] = bson.M{"$all": strings.Split(tags, ",")}
	}
	switch r.Query("hasText") {
	case "true":
		filter["text"] = bson.M{"$ne": ""}
	case "false":
		filter["text"] = ""
	}
	if err := dateRange(r, filter, "createdAt"); err != nil {
		return nil, err
	}
	page, err := a.documents.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{
		"name": "name", "type": "type", "size": "size", "status": "status", "createdAt": "createdAt",
	}))
	if err != nil {
		return nil, err
	}
	return convertPage(page, func(doc Document) documentView {
		view := a.documentView(doc)
		if view.OCRText != nil && len(*view.OCRText) > 300 { // the full text is on the document itself
			short := strings.ToValidUTF8((*view.OCRText)[:300], "")
			view.OCRText = &short
		}
		return view
	}), nil
}

func (a *API) loadDocument(r *httpapi.Request) (*Document, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return a.documents.Get(r.Context(), r.TenantID(), id)
}

func (a *API) getDocument(r *httpapi.Request) (interface{}, error) {
	doc, err := a.loadDocument(r)
	if err != nil {
		return nil, err
	}
	return a.documentView(*doc), nil
}

type documentInput struct {
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	Type        *string   `json:"type"`
	EntityType  *string   `json:"entityType"`
	EntityID    *string   `json:"entityId"`
	Tags        *[]string `json:"tags"`
}

func (in *documentInput) apply(doc *Document) error {
	set(&doc.Name, in.Name)
	set(&doc.Description, in.Description)
	set(&doc.Type, in.Type)
	set(&doc.EntityType, in.EntityType)
	set(&doc.EntityID, in.EntityID)
	if in.Tags != nil {
		doc.Tags = []string{}
		for _, tag := range *in.Tags {
			if tag = strings.TrimSpace(tag); tag != "" && !slices.Contains(doc.Tags, tag) && len(doc.Tags) < 50 {
				doc.Tags = append(doc.Tags, tag)
			}
		}
	}
	doc.Name = strings.TrimSpace(doc.Name)
	if !slices.Contains(documentTypes, doc.Type) {
		return apperr.InvalidArgument("document type is not valid")
	}
	doc.UpdatedAt = now()
	return cmp.Or(checkText("name", doc.Name, true), checkText("description", doc.Description, false), checkText("tags", strings.Join(doc.Tags, ","), false))
}

// detectType works out the type of a file from its content. The name only decides
// between types that look the same, such as office files, which are all zip archives.
func detectType(name string, data []byte) string {
	detected, _, _ := mime.ParseMediaType(http.DetectContentType(data))
	extension := strings.ToLower(filepath.Ext(name))
	switch {
	case detected == "application/zip" && extension == ".docx":
		return uploadTypes[7]
	case detected == "application/zip" && extension == ".xlsx":
		return uploadTypes[8]
	case detected == "application/zip" && extension == ".pptx":
		return uploadTypes[9]
	case detected == "text/plain" && extension == ".csv":
		return "text/csv"
	}
	return detected
}

func (a *API) uploadDocument(r *httpapi.Request) (interface{}, error) {
	r.Body = io.NopCloser(io.LimitReader(r.Body, maxFileSize+1<<20))
	file, header, err := r.FormFile("file")
	if err != nil {
		return nil, apperr.InvalidArgument("choose a file of at most %d MB", maxFileSize>>20)
	}
	defer file.Close()
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read upload: %w", err)
	}
	if len(data) == 0 || len(data) > maxFileSize {
		return nil, apperr.InvalidArgument("choose a file of at most %d MB", maxFileSize>>20)
	}
	name := filepath.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	mimeType := detectType(name, data)
	if !slices.Contains(uploadTypes, mimeType) {
		return nil, apperr.InvalidArgument("files of this type cannot be uploaded")
	}

	sum := sha256.Sum256(data)
	doc := &Document{
		ID: uuid.New(), TenantID: r.Tenant, Name: name, OriginalName: name, Type: "other", Status: "processing", MimeType: mimeType,
		Size: len(data), Checksum: hex.EncodeToString(sum[:]), Tags: []string{}, UploadedBy: r.Identity.Email, CreatedAt: now(),
	}
	if strings.HasPrefix(mimeType, "image/") {
		doc.Type = "image"
	}
	field := func(key string) *string {
		if value := r.FormValue(key); value != "" {
			return &value
		}
		return nil
	}
	in := documentInput{Name: field("name"), Description: field("description"), Type: field("type"), EntityType: field("entityType"), EntityID: field("entityId")}
	if tags := field("tags"); tags != nil {
		list := strings.Split(*tags, ",")
		in.Tags = &list
	}
	if err := in.apply(doc); err != nil {
		return nil, err
	}
	if err := a.files.Upload(r.Context(), DocumentBucket, fileKey(doc), data, mimeType); err != nil {
		return nil, err
	}
	if err := a.documents.Insert(r.Context(), doc); err != nil {
		a.undo(r.Context(), "delete file", func(ctx context.Context) error { return a.files.Delete(ctx, DocumentBucket, fileKey(doc)) })
		return nil, err
	}
	a.record(r, "document", "uploaded", doc.ID, doc.Name)
	go a.processDocument(*doc)
	return httpapi.Created(a.documentView(*doc)), nil
}

func fileKey(doc *Document) string      { return doc.TenantID.String() + "/" + doc.ID.String() }
func thumbnailKey(doc *Document) string { return fileKey(doc) + "-thumbnail" }

func (a *API) updateDocument(r *httpapi.Request) (interface{}, error) {
	var in documentInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	doc, err := a.loadDocument(r)
	if err != nil {
		return nil, err
	}
	if err := in.apply(doc); err != nil {
		return nil, err
	}
	// Only these fields, so that text recognition running at the same time is kept.
	doc, err = a.documents.UpdateWhere(r.Context(), r.TenantID(), bson.M{"_id": doc.ID}, bson.M{"$set": bson.M{
		"name": doc.Name, "description": doc.Description, "type": doc.Type, "entityType": doc.EntityType, "entityId": doc.EntityID,
		"tags": doc.Tags, "updatedAt": doc.UpdatedAt,
	}})
	if err != nil {
		return nil, err
	}
	a.record(r, "document", "updated", doc.ID, doc.Name)
	return a.documentView(*doc), nil
}

func (a *API) deleteDocument(r *httpapi.Request) (interface{}, error) {
	doc, err := a.loadDocument(r)
	if err != nil {
		return nil, err
	}
	if err := a.documents.Delete(r.Context(), r.TenantID(), doc.ID.String(), nil); err != nil {
		return nil, err
	}
	a.undo(r.Context(), "delete file", func(ctx context.Context) error {
		return errors.Join(a.files.Delete(ctx, DocumentBucket, fileKey(doc)), a.files.Delete(ctx, DocumentBucket, thumbnailKey(doc)))
	})
	a.record(r, "document", "deleted", doc.ID, doc.Name)
	return nil, nil
}

func (a *API) documentLink(r *httpapi.Request) (interface{}, error) {
	doc, err := a.loadDocument(r)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"url": a.link(doc, "file"), "expiresAt": now().Add(linkLifetime)}, nil
}

func (a *API) documentText(r *httpapi.Request) (interface{}, error) {
	doc, err := a.loadDocument(r)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"text": doc.Text, "confidence": doc.Confidence, "status": doc.Status, "note": doc.Note}, nil
}

func (a *API) serveDocument(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	tenantID, id, kind, expires := query.Get("tenant"), r.PathValue("id"), query.Get("kind"), query.Get("expires")
	seconds, err := strconv.ParseInt(expires, 10, 64)
	if err != nil || !hmac.Equal([]byte(query.Get("signature")), []byte(a.signLink(tenantID, id, kind, expires))) || time.Now().Unix() > seconds {
		httpapi.WriteError(w, apperr.Forbidden("this link is invalid or has expired"))
		return
	}
	doc, err := a.documents.Get(r.Context(), tenantID, id)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	key, contentType := fileKey(doc), doc.MimeType
	if kind == "thumbnail" {
		key, contentType = thumbnailKey(doc), "image/jpeg"
	}
	data, err := a.files.Download(r.Context(), DocumentBucket, key)
	if err != nil {
		a.log.New(r.Context()).Error("Failed to read document", "document_id", id, "error", err)
		httpapi.WriteError(w, err)
		return
	}
	disposition := "attachment"
	if query.Get("download") == "" && (contentType == "application/pdf" || strings.HasPrefix(contentType, "image/")) {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": doc.OriginalName}))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "private, max-age=600")
	_, _ = w.Write(data)
}

func (a *API) reprocessDocument(r *httpapi.Request) (interface{}, error) {
	doc, err := a.loadDocument(r)
	if err != nil {
		return nil, err
	}
	doc, err = a.documents.UpdateWhere(r.Context(), r.TenantID(), bson.M{"_id": doc.ID, "status": bson.M{"$ne": "processing"}},
		bson.M{"$set": bson.M{"status": "processing", "updatedAt": now()}})
	if err != nil {
		return nil, err
	}
	go a.processDocument(*doc)
	return a.documentView(*doc), nil
}

// ResumeDocuments continues work that was interrupted by a restart.
func (a *API) ResumeDocuments(ctx context.Context) error {
	pending, err := a.documents.FindInAllTenants(ctx, bson.M{"status": "processing", "updatedAt": bson.M{"$lt": now().Add(-2 * processTimeout)}}, 100)
	if err != nil {
		return err
	}
	for _, doc := range pending {
		a.processDocument(doc)
	}
	return nil
}

// processDocument makes a thumbnail and reads the text of a document. A few documents
// are processed at a time, the rest wait.
func (a *API) processDocument(doc Document) {
	a.jobs <- struct{}{}
	defer func() { <-a.jobs }()
	ctx, cancel := context.WithTimeout(context.Background(), processTimeout)
	defer cancel()

	update := bson.M{"status": "processed", "processingNote": ""}
	data, err := a.files.Download(ctx, DocumentBucket, fileKey(&doc))
	if err == nil {
		var text, note string
		var confidence float64
		text, confidence, note, err = extractText(ctx, doc.MimeType, data)
		update["text"], update["confidence"], update["processingNote"] = text, confidence, note
		if strings.HasPrefix(doc.MimeType, "image/") {
			if small, thumbnailErr := thumbnail(data); thumbnailErr != nil {
				err = errors.Join(err, thumbnailErr)
			} else if uploadErr := a.replaceFile(ctx, thumbnailKey(&doc), small, "image/jpeg"); uploadErr != nil {
				err = errors.Join(err, uploadErr)
			} else {
				update["hasThumbnail"] = true
			}
		}
	}
	if err != nil {
		a.log.New(ctx).Error("Failed to process document", "document_id", doc.ID.String(), "error", err)
		update["status"], update["processingNote"] = "failed", "The content of this file could not be read"
	}
	update["updatedAt"] = now()
	_, err = a.documents.UpdateWhere(context.WithoutCancel(ctx), doc.TenantID.String(), bson.M{"_id": doc.ID}, bson.M{"$set": update})
	if err != nil && !apperr.Is(err, apperr.CodeConflict) { // a conflict means that it was deleted
		a.log.New(ctx).Error("Failed to save document", "document_id", doc.ID.String(), "error", err)
	}
}

func (a *API) replaceFile(ctx context.Context, key string, data []byte, contentType string) error {
	if err := a.files.Delete(ctx, DocumentBucket, key); err != nil {
		return err
	}
	return a.files.Upload(ctx, DocumentBucket, key, data, contentType)
}

func thumbnail(data []byte) ([]byte, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to read image: %w", err)
	}
	if config.Width*config.Height > maxPixels {
		return nil, fmt.Errorf("image is too large: %dx%d", config.Width, config.Height)
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to read image: %w", err)
	}
	width, height := config.Width, config.Height
	if longest := max(width, height); longest > thumbnailSize {
		width, height = max(1, width*thumbnailSize/longest), max(1, height*thumbnailSize/longest)
	}
	target := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(target, target.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(target, target.Bounds(), source, source.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, target, &jpeg.Options{Quality: 82}); err != nil {
		return nil, fmt.Errorf("failed to write thumbnail: %w", err)
	}
	return out.Bytes(), nil
}

// extractText returns the text of a file, how certain it is in percent, and a note if
// text could not be read because a program is not installed.
func extractText(ctx context.Context, mimeType string, data []byte) (string, float64, string, error) {
	switch {
	case strings.HasPrefix(mimeType, "text/"):
		return limitText(string(data)), 100, "", nil
	case mimeType == "application/pdf":
		if _, err := exec.LookPath("pdftotext"); err != nil {
			return "", 0, "Text was not read because pdftotext is not installed on the server", nil
		}
		text, err := runOnFile(ctx, data, "pdftotext", func(path string) []string { return []string{"-q", "-enc", "UTF-8", path, "-"} })
		text = strings.TrimSpace(strings.ReplaceAll(text, "\f", "\n"))
		if err == nil && text == "" {
			return "", 0, "This PDF contains no text, it may be a scan", nil
		}
		return limitText(text), 100, "", err
	case strings.HasPrefix(mimeType, "image/"):
		if _, err := exec.LookPath("tesseract"); err != nil {
			return "", 0, "Text was not read because tesseract is not installed on the server", nil
		}
		table, err := runOnFile(ctx, data, "tesseract", func(path string) []string { return []string{path, "-", "tsv"} })
		text, confidence := parseOCR(table)
		return limitText(text), confidence, "", err
	}
	return "", 0, "", nil
}

func limitText(text string) string {
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "")
	if len(text) > maxStoredText {
		text = strings.ToValidUTF8(text[:maxStoredText], "")
	}
	return text
}

func runOnFile(ctx context.Context, data []byte, program string, arguments func(path string) []string) (string, error) {
	directory, err := os.MkdirTemp("", "erp-document-")
	if err != nil {
		return "", fmt.Errorf("failed to create folder: %w", err)
	}
	defer os.RemoveAll(directory)
	path := filepath.Join(directory, "file")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}
	output, err := exec.CommandContext(ctx, program, arguments(path)...).Output()
	if err != nil {
		return "", fmt.Errorf("%s failed: %w", program, err)
	}
	return string(output), nil
}

// parseOCR reads tesseract's table: one row per word with its line and confidence.
func parseOCR(table string) (string, float64) {
	var out strings.Builder
	var sum float64
	words, line := 0, ""
	for row := range strings.SplitSeq(table, "\n") {
		cells := strings.Split(strings.TrimRight(row, "\r"), "\t")
		if len(cells) < 12 || cells[0] != "5" {
			continue
		}
		word := strings.TrimSpace(cells[11])
		confidence, err := strconv.ParseFloat(cells[10], 64)
		if word == "" || err != nil || confidence < 0 || !utf8.ValidString(word) {
			continue
		}
		if current := strings.Join(cells[1:5], "-"); words > 0 && current != line {
			out.WriteByte('\n')
			line = current
		} else if words > 0 {
			out.WriteByte(' ')
		} else {
			line = current
		}
		out.WriteString(word)
		sum += confidence
		words++
	}
	if words == 0 {
		return "", 0
	}
	return out.String(), float64(int(sum/float64(words)*10)) / 10
}
