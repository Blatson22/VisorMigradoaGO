package handlers

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/sessions"

	"visorpdf/internal/config"
	"visorpdf/internal/conversions"
	"visorpdf/internal/models"
	"visorpdf/internal/store"
	"visorpdf/web"
)

const sessionName = "docvault"

type Handler struct {
	cfg    *config.Config
	store  *store.JSONStore
	tmpl   *template.Template
	sess   *sessions.CookieStore
	logger *log.Logger
}

type Flash struct {
	Category string
	Message  string
}

type DocVM struct {
	ID            int64
	Filename      string
	FilenameLower string
	FileURL       string
	ViewURL       string
	DeleteURL     string
	Category      string
	Extension     string
	SizeLabel      string
	DateLabel      string
	DateTimeLabel  string
	Timestamp      int64
	SizeBytes      int64
	OptimizeHint   bool
	SizeMB         float64
}

type CategoryTab struct {
	Value string
	Label string
}

type IndexData struct {
	Title            string
	Documents        []DocVM
	Flash            []Flash
	DocCount         int
	Categories       []string
	CategoryTabs     []CategoryTab
	ShowFilters      bool
	UploadURL        string
}

type ViewData struct {
	Title       string
	Document    DocVM
	FileAbsURL  string
	FileURL     string
	ConvertURL  string
	Category    string
	Flash       []Flash
	HasTools    bool
}

func New(cfg *config.Config, st *store.JSONStore, logger *log.Logger) (*Handler, error) {
	sess := sessions.NewCookieStore([]byte(cfg.SecretKey))
	sess.Options.HttpOnly = true
	sess.Options.SameSite = http.SameSiteLaxMode
	sess.Options.Secure = false

	funcMap := template.FuncMap{
		"sub":          func(a, b int) int { return a - b },
		"queryEscape":  url.QueryEscape,
		"printf":       fmt.Sprintf,
	}

	tmpl, err := template.New("").Funcs(funcMap).ParseFS(web.TemplateFS, "templates/index.html", "templates/view.html")
	if err != nil {
		return nil, err
	}

	return &Handler{
		cfg:    cfg,
		store:  st,
		tmpl:   tmpl,
		sess:   sess,
		logger: logger,
	}, nil
}

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()

	r.Get("/", h.Index)
	r.Post("/upload", h.Upload)
	r.Get("/files/{filename}", h.ServeFile)
	r.Post("/delete/{id}", h.Delete)
	r.Get("/view/{id}", h.View)
	r.Get("/convert/{id}", h.Convert)
	r.Post("/merge", h.Merge)

	staticFS, err := fs.Sub(web.StaticFS, "static")
	if err != nil {
		h.logger.Fatalf("static files: %v", err)
	}
	fileServer := http.FileServer(http.FS(staticFS))
	r.Handle("/static/*", http.StripPrefix("/static/", fileServer))

	return r
}

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	docs, err := h.store.ListDocuments(ctx)
	if err != nil {
		h.logger.Printf("list documents: %v", err)
		http.Error(w, "Error interno", http.StatusInternalServerError)
		return
	}

	session, _ := h.sess.Get(r, sessionName)
	var flash []Flash
	if flashes := session.Flashes(); len(flashes) > 0 {
		for _, f := range flashes {
			if fm, ok := f.(Flash); ok {
				flash = append(flash, fm)
			}
		}
		_ = session.Save(r, w)
	}

	vms := make([]DocVM, 0, len(docs))
	seen := map[string]bool{}
	var cats []string
	order := []string{"pdf", "image", "video", "audio", "text", "office", "archive", "other"}
	labels := map[string]string{
		"pdf": "PDF", "image": "Imágenes", "video": "Vídeo", "audio": "Audio",
		"text": "Texto", "office": "Office", "archive": "Archivos", "other": "Otros",
	}

	for _, d := range docs {
		vm := h.docVM(r, d)
		vms = append(vms, vm)
		c := d.Category()
		if !seen[c] {
			seen[c] = true
			cats = append(cats, c)
		}
	}
	sort.SliceStable(cats, func(i, j int) bool {
		ii := indexOf(order, cats[i])
		jj := indexOf(order, cats[j])
		if ii != jj {
			return ii < jj
		}
		return cats[i] < cats[j]
	})

	var tabs []CategoryTab
	for _, c := range cats {
		lbl := labels[c]
		if lbl == "" {
			lbl = c
		}
		tabs = append(tabs, CategoryTab{Value: c, Label: lbl})
	}

	data := IndexData{
		Title:        "DocVault — Mi Biblioteca",
		Documents:    vms,
		Flash:        flash,
		DocCount:     len(vms),
		Categories:   cats,
		CategoryTabs: tabs,
		ShowFilters:  len(cats) > 1,
		UploadURL:    "/upload",
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.ExecuteTemplate(w, "index.html", data); err != nil {
		h.logger.Printf("template index: %v", err)
	}
}

func indexOf(slice []string, s string) int {
	for i, v := range slice {
		if v == s {
			return i
		}
	}
	return len(slice) + 99
}

func (h *Handler) docVM(r *http.Request, d models.Document) DocVM {
	fn := url.PathEscape(d.Filename)
	vm := DocVM{
		ID:            d.ID,
		Filename:      d.Filename,
		FilenameLower: strings.ToLower(d.Filename),
		FileURL:       "/files/" + fn,
		ViewURL:       fmt.Sprintf("/view/%d", d.ID),
		DeleteURL:     fmt.Sprintf("/delete/%d", d.ID),
		Category:  d.Category(),
		Extension: d.Extension(),
		SizeLabel: formatSize(d.Size),
		DateLabel:     d.UploadDate.UTC().Format("02 Jan 2006"),
		DateTimeLabel: d.UploadDate.UTC().Format("02 Jan 2006 · 15:04"),
		Timestamp:     d.UploadDate.Unix(),
		SizeBytes:     d.Size,
		SizeMB:        float64(d.Size) / 1048576,
	}
	if d.Category() == "image" && d.Size > 500_000 {
		vm.OptimizeHint = true
	}
	return vm
}

func formatSize(n int64) string {
	kb := float64(n) / 1024
	if kb >= 1024 {
		return fmt.Sprintf("%.1f MB", kb/1024)
	}
	return fmt.Sprintf("%.1f KB", kb)
}

func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseMultipartForm(config.MaxUploadBytes); err != nil {
		h.jsonOrFlash(w, r, http.StatusBadRequest, "No se pudo leer el archivo (demasiado grande o corrupto).", true)
		return
	}

	ajax := r.Header.Get("X-Requested-With") == "XMLHttpRequest"
	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		h.jsonOrFlash(w, r, http.StatusBadRequest, "No seleccionaste ningún archivo.", ajax)
		return
	}

	var saved []string
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			continue
		}
		name := secureFilename(fh.Filename)
		if name == "" || !conversions.AllowedFilename(name) {
			_ = f.Close()
			if ajax {
				h.writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": fmt.Sprintf("Tipo de archivo no permitido: %s", fh.Filename)})
				return
			}
			continue
		}
		unique := uniqueName(h.cfg.UploadDir, name)
		dstPath := filepath.Join(h.cfg.UploadDir, unique)
		out, err := os.Create(dstPath)
		if err != nil {
			_ = f.Close()
			h.logger.Printf("create upload: %v", err)
			continue
		}
		n, err := io.Copy(out, f)
		_ = f.Close()
		_ = out.Close()
		if err != nil {
			_ = os.Remove(dstPath)
			h.logger.Printf("save upload: %v", err)
			continue
		}

		doc := models.Document{
			Filename:   unique,
			Filepath:   dstPath,
			UploadDate: time.Now().UTC(),
			Size:       n,
		}
		if _, err := h.store.InsertDocument(ctx, doc); err != nil {
			_ = os.Remove(dstPath)
			h.logger.Printf("db insert: %v", err)
			continue
		}
		saved = append(saved, unique)
	}

	if len(saved) == 0 {
		h.jsonOrFlash(w, r, http.StatusBadRequest, "No se pudo guardar ningún archivo.", ajax)
		return
	}

	if ajax {
		h.writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"message": fmt.Sprintf("%d archivo(s) subido(s) correctamente.", len(saved)),
			"files":   saved,
		})
		return
	}

	session, _ := h.sess.Get(r, sessionName)
	for _, name := range saved {
		session.AddFlash(Flash{Category: "success", Message: fmt.Sprintf("'%s' subido correctamente.", name)})
	}
	_ = session.Save(r, w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) jsonOrFlash(w http.ResponseWriter, r *http.Request, code int, msg string, ajax bool) {
	if ajax {
		h.writeJSON(w, code, map[string]any{"ok": false, "error": msg})
		return
	}
	session, _ := h.sess.Get(r, sessionName)
	session.AddFlash(Flash{Category: "error", Message: msg})
	_ = session.Save(r, w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (h *Handler) ServeFile(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "filename")
	name, err := url.PathUnescape(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	name = filepath.Base(name)
	path := filepath.Join(h.cfg.UploadDir, name)
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, path)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	doc, err := h.store.GetDocument(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := os.Remove(doc.Filepath); err != nil && !os.IsNotExist(err) {
		h.logger.Printf("remove file: %v", err)
	}
	if err := h.store.DeleteDocument(ctx, id); err != nil {
		h.logger.Printf("delete db: %v", err)
	}
	session, _ := h.sess.Get(r, sessionName)
	session.AddFlash(Flash{Category: "success", Message: fmt.Sprintf("'%s' eliminado correctamente.", doc.Filename)})
	_ = session.Save(r, w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) View(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	doc, err := h.store.GetDocument(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	fn := url.PathEscape(doc.Filename)
	host := r.Host
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	absFileURL := fmt.Sprintf("%s://%s/files/%s", scheme, host, fn)

	vm := h.docVM(r, doc)
	cat := doc.Category()
	hasTools := cat == "pdf" || cat == "image" || cat == "video" || cat == "audio"
	data := ViewData{
		Title:      doc.Filename + " — DocVault",
		Document:   vm,
		FileAbsURL: absFileURL,
		FileURL:    "/files/" + fn,
		ConvertURL: fmt.Sprintf("/convert/%d", doc.ID),
		Category:   cat,
		HasTools:   hasTools,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.ExecuteTemplate(w, "view.html", data); err != nil {
		h.logger.Printf("template view: %v", err)
	}
}

var mimeByExt = map[string]string{
	"mp3": "audio/mpeg", "wav": "audio/wav", "ogg": "audio/ogg",
	"aac": "audio/aac", "docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"pdf": "application/pdf", "zip": "application/zip",
	"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "webp": "image/webp",
	"txt": "text/plain; charset=utf-8",
}

func (h *Handler) Convert(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "ID inválido"})
		return
	}
	doc, err := h.store.GetDocument(ctx, id)
	if err != nil {
		h.writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "No encontrado"})
		return
	}

	ctype := r.URL.Query().Get("type")
	stem := strings.TrimSuffix(doc.Filename, filepath.Ext(doc.Filename))

	var outPath string
	var dlName string

	switch ctype {
	case "video_to_mp3":
		outPath, err = conversions.VideoToAudio(ctx, doc.Filepath, "mp3")
		dlName = stem + ".mp3"
	case "video_to_wav":
		outPath, err = conversions.VideoToAudio(ctx, doc.Filepath, "wav")
		dlName = stem + ".wav"
	case "audio_to_mp3":
		outPath, err = conversions.AudioConvert(ctx, doc.Filepath, "mp3")
		dlName = stem + ".mp3"
	case "audio_to_wav":
		outPath, err = conversions.AudioConvert(ctx, doc.Filepath, "wav")
		dlName = stem + ".wav"
	case "audio_to_ogg":
		outPath, err = conversions.AudioConvert(ctx, doc.Filepath, "ogg")
		dlName = stem + ".ogg"
	case "pdf_to_word":
		outPath, err = conversions.PdfToWord(ctx, doc.Filepath)
		dlName = stem + ".docx"
	case "pdf_to_images":
		outPath, err = conversions.PdfToImages(ctx, doc.Filepath)
		dlName = stem + "_pages.zip"
	case "compress_pdf":
		outPath, err = conversions.CompressPDF(ctx, doc.Filepath)
		dlName = stem + "_compressed.pdf"
	case "image_to_pdf":
		outPath, err = conversions.ImageToPDF(ctx, doc.Filepath)
		dlName = stem + ".pdf"
	case "image_to_jpg":
		outPath, err = conversions.ImageConvert(ctx, doc.Filepath, "jpg")
		dlName = stem + ".jpg"
	case "image_to_png":
		outPath, err = conversions.ImageConvert(ctx, doc.Filepath, "png")
		dlName = stem + ".png"
	case "image_to_webp":
		outPath, err = conversions.ImageConvert(ctx, doc.Filepath, "webp")
		dlName = stem + ".webp"
	case "optimize_whatsapp":
		outPath, err = conversions.OptimizeImage(ctx, doc.Filepath, "whatsapp")
		dlName = stem + "_whatsapp.jpg"
	case "optimize_email":
		outPath, err = conversions.OptimizeImage(ctx, doc.Filepath, "email")
		dlName = stem + "_email.jpg"
	case "ocr_to_text":
		outPath, err = conversions.OCRToText(ctx, doc.Filepath, doc)
		dlName = stem + ".txt"
	case "ocr_to_word":
		outPath, err = conversions.OCRToWord(ctx, doc.Filepath, doc)
		dlName = stem + "_ocr.docx"
	default:
		h.writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": fmt.Sprintf("Conversión desconocida: %s", ctype)})
		return
	}

	if err != nil {
		h.writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(outPath)), ".")
	mt := mimeByExt[ext]
	if mt == "" {
		mt = "application/octet-stream"
	}
	defer func() { _ = os.Remove(outPath) }()

	f, err := os.Open(outPath)
	if err != nil {
		h.writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", mt)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, dlName))
	_, _ = io.Copy(w, f)
}

type mergeReq struct {
	IDs  []int64 `json:"ids"`
	Name string  `json:"name"`
}

func (h *Handler) Merge(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req mergeReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "JSON inválido"})
		return
	}
	if len(req.IDs) < 2 {
		h.writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Selecciona al menos 2 archivos."})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "combinado.pdf"
	}
	if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name += ".pdf"
	}

	var paths []string
	for _, id := range req.IDs {
		doc, err := h.store.GetDocument(ctx, id)
		if err != nil {
			h.writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Archivo no encontrado"})
			return
		}
		paths = append(paths, doc.Filepath)
	}

	outPath, err := conversions.MergeToPDF(ctx, paths)
	if err != nil {
		h.writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	defer func() { _ = os.Remove(outPath) }()

	f, err := os.Open(outPath)
	if err != nil {
		h.writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	_, _ = io.Copy(w, f)
}

func secureFilename(s string) string {
	s = filepath.Base(s)
	s = strings.ReplaceAll(s, "\x00", "")
	if s == "" || s == "." {
		return "file"
	}
	return s
}

func uniqueName(dir, filename string) string {
	base := strings.TrimSuffix(filename, filepath.Ext(filename))
	ext := filepath.Ext(filename)
	candidate := filename
	n := 1
	for {
		if _, err := os.Stat(filepath.Join(dir, candidate)); os.IsNotExist(err) {
			return candidate
		}
		candidate = fmt.Sprintf("%s_%d%s", base, n, ext)
		n++
	}
}
