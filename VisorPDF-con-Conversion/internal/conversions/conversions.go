package conversions

import (
	"archive/zip"
	"context"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"

	"visorpdf/internal/docx"
	"visorpdf/internal/models"
)

var blocked = map[string]struct{}{
	"exe": {}, "bat": {}, "sh": {}, "cmd": {}, "msi": {}, "com": {}, "vbs": {}, "ps1": {},
}

func AllowedFilename(filename string) bool {
	if !strings.Contains(filename, ".") {
		return false
	}
	ext := strings.ToLower(filename[strings.LastIndex(filename, ".")+1:])
	_, bad := blocked[ext]
	return !bad
}

func tmpFile(suffix string) (string, error) {
	f, err := os.CreateTemp("", "docvault-*"+suffix)
	if err != nil {
		return "", err
	}
	name := f.Name()
	_ = f.Close()
	return name, nil
}

func run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %v: %w\n%s", name, args, err, string(out))
	}
	return string(out), nil
}

func findBin(candidates ...string) string {
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

// VideoToAudio uses ffmpeg.
func VideoToAudio(ctx context.Context, inputPath, fmtOut string) (outPath string, err error) {
	ffmpeg := findBin("ffmpeg")
	if ffmpeg == "" {
		return "", fmt.Errorf("ffmpeg no está instalado o no está en PATH")
	}
	outPath, err = tmpFile("." + fmtOut)
	if err != nil {
		return "", err
	}
	codec := map[string]string{
		"mp3": "libmp3lame", "wav": "pcm_s16le", "ogg": "libvorbis", "aac": "aac",
	}[fmtOut]
	if codec == "" {
		codec = "libmp3lame"
	}
	_, err = run(ctx, ffmpeg, "-y", "-i", inputPath, "-vn", "-acodec", codec, outPath)
	if err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

// AudioConvert uses ffmpeg.
func AudioConvert(ctx context.Context, inputPath, fmtOut string) (outPath string, err error) {
	ffmpeg := findBin("ffmpeg")
	if ffmpeg == "" {
		return "", fmt.Errorf("ffmpeg no está instalado o no está en PATH")
	}
	outPath, err = tmpFile("." + fmtOut)
	if err != nil {
		return "", err
	}
	codec := map[string]string{
		"mp3": "libmp3lame", "wav": "pcm_s16le", "ogg": "libvorbis", "aac": "aac",
	}[fmtOut]
	if codec == "" {
		codec = "copy"
	}
	_, err = run(ctx, ffmpeg, "-y", "-i", inputPath, "-acodec", codec, outPath)
	if err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

// PdfToWord uses LibreOffice headless (same practical requirement as many servers).
func PdfToWord(ctx context.Context, inputPath string) (outPath string, err error) {
	soffice := findBin("libreoffice", "soffice", "lowriter")
	if soffice == "" {
		return "", fmt.Errorf("LibreOffice no encontrado (instala libreoffice-writer o añade soffice al PATH)")
	}
	base := filepath.Base(inputPath)
	outDir, err := os.MkdirTemp("", "docvault-lo-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(outDir) }()

	// Copy input to temp dir with stable name for conversion
	tmpIn := filepath.Join(outDir, base)
	if err := copyFile(inputPath, tmpIn); err != nil {
		return "", err
	}

	_, err = run(ctx, soffice, "--headless", "--convert-to", "docx", "--outdir", outDir, tmpIn)
	if err != nil {
		return "", err
	}
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	candidate := filepath.Join(outDir, stem+".docx")
	if _, err := os.Stat(candidate); err != nil {
		return "", fmt.Errorf("LibreOffice no generó el DOCX esperado: %w", err)
	}
	outPath, err = tmpFile(".docx")
	if err != nil {
		return "", err
	}
	if err := os.Rename(candidate, outPath); err != nil {
		if err2 := copyFile(candidate, outPath); err2 != nil {
			_ = os.Remove(outPath)
			return "", err2
		}
	}
	return outPath, nil
}

// PdfToImages renders each PDF page to PNG and zips them (requires poppler pdftoppm).
func PdfToImages(ctx context.Context, inputPath string) (outPath string, err error) {
	pdftoppm := findBin("pdftoppm")
	if pdftoppm == "" {
		return "", fmt.Errorf("pdftoppm no encontrado (paquete poppler-utils)")
	}
	work, err := os.MkdirTemp("", "docvault-pdfimg-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(work) }()

	prefix := filepath.Join(work, "page")
	_, err = run(ctx, pdftoppm, "-png", "-r", "144", inputPath, prefix)
	if err != nil {
		return "", err
	}

	outPath, err = tmpFile(".zip")
	if err != nil {
		return "", err
	}
	zf, err := os.Create(outPath)
	if err != nil {
		return "", err
	}
	defer zf.Close()

	zw := zip.NewWriter(zf)
	entries, _ := filepath.Glob(filepath.Join(work, "page-*.png"))
	if len(entries) == 0 {
		_ = zw.Close()
		_ = zf.Close()
		_ = os.Remove(outPath)
		return "", fmt.Errorf("pdftoppm no produjo imágenes PNG")
	}
	for _, p := range entries {
		name := filepath.Base(p)
		w, err := zw.Create(name)
		if err != nil {
			_ = zw.Close()
			_ = os.Remove(outPath)
			return "", err
		}
		f, err := os.Open(p)
		if err != nil {
			_ = zw.Close()
			_ = os.Remove(outPath)
			return "", err
		}
		_, err = io.Copy(w, f)
		_ = f.Close()
		if err != nil {
			_ = zw.Close()
			_ = os.Remove(outPath)
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

// ImageToPDF uses pdfcpu CLI when available; otherwise returns a clear error.
func ImageToPDF(ctx context.Context, inputPath string) (outPath string, err error) {
	pdfcpu := findBin("pdfcpu")
	if pdfcpu == "" {
		return "", fmt.Errorf("pdfcpu no encontrado: instala pdfcpu (https://pdfcpu.io) o coloca el binario en PATH")
	}
	outPath, err = tmpFile(".pdf")
	if err != nil {
		return "", err
	}
	_, err = run(ctx, pdfcpu, "import", outPath, inputPath)
	if err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

func ImageConvert(ctx context.Context, inputPath, fmtOut string) (outPath string, err error) {
	f, err := os.Open(inputPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return "", err
	}
	outPath, err = tmpFile("." + fmtOut)
	if err != nil {
		return "", err
	}

	switch strings.ToLower(fmtOut) {
	case "jpg", "jpeg":
		img = imaging.Clone(img)
		of, err := os.Create(outPath)
		if err != nil {
			_ = os.Remove(outPath)
			return "", err
		}
		err = jpeg.Encode(of, img, &jpeg.Options{Quality: 92})
		_ = of.Close()
		if err != nil {
			_ = os.Remove(outPath)
			return "", err
		}
	case "png":
		of, err := os.Create(outPath)
		if err != nil {
			_ = os.Remove(outPath)
			return "", err
		}
		err = png.Encode(of, img)
		_ = of.Close()
		if err != nil {
			_ = os.Remove(outPath)
			return "", err
		}
	case "webp":
		cwebp := findBin("cwebp")
		if cwebp == "" {
			_ = os.Remove(outPath)
			return "", fmt.Errorf("cwebp no encontrado (paquete libwebp-tools); instálalo para exportar WebP")
		}
		if _, err := run(ctx, cwebp, "-q", "82", inputPath, "-o", outPath); err != nil {
			_ = os.Remove(outPath)
			return "", err
		}
	case "gif":
		of, err := os.Create(outPath)
		if err != nil {
			_ = os.Remove(outPath)
			return "", err
		}
		err = gif.Encode(of, img, nil)
		_ = of.Close()
		if err != nil {
			_ = os.Remove(outPath)
			return "", err
		}
	default:
		_ = os.Remove(outPath)
		return "", fmt.Errorf("formato de imagen no soportado: %s", fmtOut)
	}
	return outPath, nil
}

func OptimizeImage(ctx context.Context, inputPath, preset string) (outPath string, err error) {
	maxPx := 1600
	quality := 85
	switch preset {
	case "whatsapp":
		maxPx, quality = 1600, 85
	case "email":
		maxPx, quality = 1200, 75
	}

	f, err := os.Open(inputPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return "", err
	}
	img = imaging.Clone(img)
	img = imaging.Fit(img, maxPx, maxPx, imaging.Lanczos)

	outPath, err = tmpFile(".jpg")
	if err != nil {
		return "", err
	}
	of, err := os.Create(outPath)
	if err != nil {
		return "", err
	}
	defer of.Close()
	if err := jpeg.Encode(of, img, &jpeg.Options{Quality: quality}); err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

// OCRToText: PDF uses pdftotext; images use tesseract.
func OCRToText(ctx context.Context, inputPath string, doc models.Document) (outPath string, err error) {
	if doc.Category() == "pdf" {
		return pdfExtractText(ctx, inputPath)
	}
	ts := findBin("tesseract")
	if ts == "" {
		return "", fmt.Errorf("tesseract no encontrado (paquete tesseract-ocr)")
	}
	outPath, err = tmpFile(".txt")
	if err != nil {
		return "", err
	}
	base := strings.TrimSuffix(outPath, ".txt")
	_, err = run(ctx, ts, inputPath, base, "-l", "spa+eng")
	if err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

func pdfExtractText(ctx context.Context, inputPath string) (outPath string, err error) {
	pdftotext := findBin("pdftotext")
	if pdftotext == "" {
		return "", fmt.Errorf("pdftotext no encontrado (poppler-utils)")
	}
	outPath, err = tmpFile(".txt")
	if err != nil {
		return "", err
	}
	_, err = run(ctx, pdftotext, "-layout", inputPath, outPath)
	if err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

// OCRToWord builds a simple DOCX from extracted text.
func OCRToWord(ctx context.Context, inputPath string, doc models.Document) (outPath string, err error) {
	txtPath, err := OCRToText(ctx, inputPath, doc)
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(txtPath) }()

	b, err := os.ReadFile(txtPath)
	if err != nil {
		return "", err
	}
	parts := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\f")
	var paras []string
	if len(parts) == 1 {
		paras = strings.Split(string(b), "\n\n")
	} else {
		paras = parts
	}

	buf, err := docx.WriteParagraphsToBuffer(paras)
	if err != nil {
		return "", err
	}
	outPath, err = tmpFile(".docx")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(outPath, buf.Bytes(), 0o644); err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

// CompressPDF uses pdfcpu optimize.
func CompressPDF(ctx context.Context, inputPath string) (outPath string, err error) {
	pdfcpu := findBin("pdfcpu")
	if pdfcpu == "" {
		return "", fmt.Errorf("pdfcpu no encontrado en PATH")
	}
	outPath, err = tmpFile(".pdf")
	if err != nil {
		return "", err
	}
	_, err = run(ctx, pdfcpu, "optimize", inputPath, outPath)
	if err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

// MergeToPDF merges PDFs and rasterizes non-PDF files via pdfcpu import to temp PDFs.
func MergeToPDF(ctx context.Context, paths []string) (outPath string, err error) {
	pdfcpu := findBin("pdfcpu")
	if pdfcpu == "" {
		return "", fmt.Errorf("pdfcpu no encontrado en PATH")
	}
	var pdfs []string
	var temps []string
	defer func() {
		for _, p := range temps {
			_ = os.Remove(p)
		}
	}()

	for _, p := range paths {
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".pdf" {
			pdfs = append(pdfs, p)
			continue
		}
		tmp, err := tmpFile(".pdf")
		if err != nil {
			return "", err
		}
		temps = append(temps, tmp)
		if _, err := run(ctx, pdfcpu, "import", tmp, p); err != nil {
			return "", err
		}
		pdfs = append(pdfs, tmp)
	}

	outPath, err = tmpFile(".pdf")
	if err != nil {
		return "", err
	}
	args := append([]string{"merge", outPath}, pdfs...)
	_, err = run(ctx, pdfcpu, args...)
	if err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
