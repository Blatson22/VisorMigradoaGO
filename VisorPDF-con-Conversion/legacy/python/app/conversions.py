import os
import subprocess
import tempfile
import zipfile
from pathlib import Path


def _tmp(suffix):
    f = tempfile.NamedTemporaryFile(suffix=suffix, delete=False)
    f.close()
    return f.name


# ── Video → Audio ─────────────────────────────────────────────────────────────
def video_to_audio(input_path, fmt="mp3"):
    out = _tmp(f".{fmt}")
    codec = {"mp3": "libmp3lame", "wav": "pcm_s16le", "ogg": "libvorbis", "aac": "aac"}.get(fmt, "libmp3lame")
    subprocess.run(["ffmpeg", "-y", "-i", input_path, "-vn", "-acodec", codec, out],
                   check=True, capture_output=True)
    return out


# ── Audio → Format ────────────────────────────────────────────────────────────
def audio_convert(input_path, fmt="mp3"):
    out = _tmp(f".{fmt}")
    codec = {"mp3": "libmp3lame", "wav": "pcm_s16le", "ogg": "libvorbis", "aac": "aac"}.get(fmt, "copy")
    subprocess.run(["ffmpeg", "-y", "-i", input_path, "-acodec", codec, out],
                   check=True, capture_output=True)
    return out


# ── PDF → Word ────────────────────────────────────────────────────────────────
def pdf_to_word(input_path):
    from pdf2docx import Converter
    out = _tmp(".docx")
    cv = Converter(input_path)
    cv.convert(out, start=0, end=None)
    cv.close()
    return out


# ── PDF → Images (ZIP of PNGs via PyMuPDF) ────────────────────────────────────
def pdf_to_images(input_path):
    import fitz
    out = _tmp(".zip")
    doc = fitz.open(input_path)
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as zf:
        for i, page in enumerate(doc):
            mat = fitz.Matrix(2, 2)
            pix = page.get_pixmap(matrix=mat)
            zf.writestr(f"page_{i + 1:03d}.png", pix.tobytes("png"))
    doc.close()
    return out


# ── Image → PDF ───────────────────────────────────────────────────────────────
def image_to_pdf(input_path):
    from PIL import Image
    out = _tmp(".pdf")
    img = Image.open(input_path).convert("RGB")
    img.save(out, "PDF")
    return out


# ── Image → Format ────────────────────────────────────────────────────────────
def image_convert(input_path, fmt):
    from PIL import Image
    out = _tmp(f".{fmt}")
    img = Image.open(input_path)
    save_fmt = "JPEG" if fmt in ("jpg", "jpeg") else fmt.upper()
    if save_fmt == "JPEG" and img.mode in ("RGBA", "LA", "P"):
        img = img.convert("RGB")
    img.save(out, save_fmt)
    return out


# ── Compress PDF (PyMuPDF) ────────────────────────────────────────────────────
def compress_pdf(input_path):
    import fitz
    out = _tmp(".pdf")
    doc = fitz.open(input_path)
    doc.save(out, garbage=4, deflate=True, clean=True)
    doc.close()
    return out


# ── Optimize Image (WhatsApp / Email) ─────────────────────────────────────────
def optimize_image(input_path, preset="whatsapp"):
    from PIL import Image
    out = _tmp(".jpg")
    presets = {
        "whatsapp": {"max_px": 1600, "quality": 85},
        "email":    {"max_px": 1200, "quality": 75},
    }
    cfg = presets.get(preset, presets["whatsapp"])
    img = Image.open(input_path)
    if img.mode in ("RGBA", "LA", "P"):
        img = img.convert("RGB")
    img.thumbnail((cfg["max_px"], cfg["max_px"]), Image.LANCZOS)
    img.save(out, "JPEG", quality=cfg["quality"], optimize=True, progressive=True)
    return out


# ── OCR → Text ────────────────────────────────────────────────────────────────
def ocr_to_text(input_path, is_pdf=False):
    out = _tmp(".txt")
    if is_pdf:
        import fitz
        doc = fitz.open(input_path)
        parts = []
        for i, page in enumerate(doc):
            parts.append(f"--- Página {i + 1} ---\n{page.get_text()}")
        doc.close()
        text = "\n\n".join(parts)
    else:
        import pytesseract
        from PIL import Image
        img = Image.open(input_path)
        text = pytesseract.image_to_string(img, lang="spa+eng")
    with open(out, "w", encoding="utf-8") as f:
        f.write(text)
    return out


# ── OCR → Word ────────────────────────────────────────────────────────────────
def ocr_to_word(input_path, is_pdf=False):
    from docx import Document as DocxDocument
    out = _tmp(".docx")
    if is_pdf:
        import fitz
        doc = fitz.open(input_path)
        pages_text = [page.get_text() for page in doc]
        doc.close()
    else:
        import pytesseract
        from PIL import Image
        img = Image.open(input_path)
        pages_text = [pytesseract.image_to_string(img, lang="spa+eng")]
    docx = DocxDocument()
    for i, text in enumerate(pages_text):
        if i > 0:
            docx.add_page_break()
        for line in text.split("\n"):
            docx.add_paragraph(line)
    docx.save(out)
    return out


# ── Merge files → single PDF ──────────────────────────────────────────────────
def merge_to_pdf(input_paths):
    import fitz
    from PIL import Image as PilImage
    out = _tmp(".pdf")
    merged = fitz.open()
    for path in input_paths:
        ext = Path(path).suffix.lower()
        if ext == ".pdf":
            sub = fitz.open(path)
            merged.insert_pdf(sub)
            sub.close()
        else:
            pil_img = PilImage.open(path)
            if pil_img.mode in ("RGBA", "LA", "P"):
                pil_img = pil_img.convert("RGB")
            tmp_pdf = _tmp(".pdf")
            pil_img.save(tmp_pdf, "PDF")
            sub = fitz.open(tmp_pdf)
            merged.insert_pdf(sub)
            sub.close()
            try:
                os.remove(tmp_pdf)
            except OSError:
                pass
    merged.save(out, garbage=4, deflate=True)
    merged.close()
    return out


# ── Legacy alias ──────────────────────────────────────────────────────────────
def merge_pdfs(paths):
    return merge_to_pdf(paths)
