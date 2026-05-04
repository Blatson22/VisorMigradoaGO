import os
from datetime import datetime
from pathlib import Path
from flask import (
    Blueprint, current_app, render_template, request,
    redirect, url_for, flash, send_from_directory, abort, jsonify, send_file,
)
from werkzeug.utils import secure_filename

from .models import Document
from . import db

bp = Blueprint("main", __name__)

BLOCKED_EXTENSIONS = {'exe', 'bat', 'sh', 'cmd', 'msi', 'com', 'vbs', 'ps1'}


def allowed_file(filename: str) -> bool:
    if '.' not in filename:
        return False
    ext = filename.rsplit('.', 1)[1].lower()
    return ext not in BLOCKED_EXTENSIONS


@bp.route("/", methods=["GET"])
def index():
    documents = Document.query.order_by(Document.upload_date.desc()).all()
    return render_template("index.html", documents=documents)


def _json_error(msg, status=400):
    return jsonify({"ok": False, "error": msg}), status

def _json_ok(msg, **extra):
    return jsonify({"ok": True, "message": msg, **extra})


@bp.route("/upload", methods=["POST"])
def upload():
    is_ajax = request.headers.get("X-Requested-With") == "XMLHttpRequest"

    files = request.files.getlist("file")
    if not files or all(f.filename == "" for f in files):
        if is_ajax:
            return _json_error("No seleccionaste ningún archivo.")
        flash("No seleccionaste ningún archivo.", "error")
        return redirect(url_for("main.index"))

    saved = []
    for file in files:
        if file.filename == "":
            continue
        if not allowed_file(file.filename):
            if is_ajax:
                return _json_error(f"Tipo de archivo no permitido: {file.filename}")
            flash(f"Tipo de archivo no permitido: {file.filename}", "error")
            continue

        filename = secure_filename(file.filename)
        upload_folder = current_app.config["UPLOAD_FOLDER"]
        base, ext = os.path.splitext(filename)
        counter = 1
        unique_name = filename
        while os.path.exists(os.path.join(upload_folder, unique_name)):
            unique_name = f"{base}_{counter}{ext}"
            counter += 1

        file_path = os.path.join(upload_folder, unique_name)
        file.save(file_path)
        size = os.path.getsize(file_path)

        doc = Document(filename=unique_name, filepath=file_path,
                       size=size, upload_date=datetime.utcnow())
        db.session.add(doc)
        saved.append(unique_name)

    db.session.commit()

    if is_ajax:
        return _json_ok(f"{len(saved)} archivo(s) subido(s) correctamente.", files=saved)

    for name in saved:
        flash(f"'{name}' subido correctamente.", "success")
    return redirect(url_for("main.index"))


@bp.route("/files/<path:filename>")
def serve_file(filename):
    upload_folder = current_app.config["UPLOAD_FOLDER"]
    return send_from_directory(upload_folder, filename)


@bp.route("/delete/<int:doc_id>", methods=["POST"])
def delete(doc_id):
    doc = Document.query.get_or_404(doc_id)
    try:
        if os.path.exists(doc.filepath):
            os.remove(doc.filepath)
    except OSError:
        pass
    db.session.delete(doc)
    db.session.commit()
    flash(f"'{doc.filename}' eliminado correctamente.", "success")
    return redirect(url_for("main.index"))


@bp.route("/view/<int:doc_id>")
def view(doc_id):
    doc = Document.query.get_or_404(doc_id)
    file_url = url_for("main.serve_file", filename=doc.filename, _external=True)
    return render_template("view.html", document=doc, file_url=file_url)


@bp.route("/convert/<int:doc_id>")
def convert(doc_id):
    from . import conversions as cv
    doc = Document.query.get_or_404(doc_id)
    ctype = request.args.get("type", "")

    MIME = {
        "mp3": "audio/mpeg", "wav": "audio/wav", "ogg": "audio/ogg",
        "aac": "audio/aac", "docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        "pdf": "application/pdf", "zip": "application/zip",
        "png": "image/png", "jpg": "image/jpeg", "webp": "image/webp",
    }

    src = doc.filepath
    stem = Path(doc.filename).stem

    try:
        if ctype == "video_to_mp3":
            out = cv.video_to_audio(src, "mp3")
            dl_name = stem + ".mp3"
        elif ctype == "video_to_wav":
            out = cv.video_to_audio(src, "wav")
            dl_name = stem + ".wav"
        elif ctype == "audio_to_mp3":
            out = cv.audio_convert(src, "mp3")
            dl_name = stem + ".mp3"
        elif ctype == "audio_to_wav":
            out = cv.audio_convert(src, "wav")
            dl_name = stem + ".wav"
        elif ctype == "audio_to_ogg":
            out = cv.audio_convert(src, "ogg")
            dl_name = stem + ".ogg"
        elif ctype == "pdf_to_word":
            out = cv.pdf_to_word(src)
            dl_name = stem + ".docx"
        elif ctype == "pdf_to_images":
            out = cv.pdf_to_images(src)
            dl_name = stem + "_pages.zip"
        elif ctype == "compress_pdf":
            out = cv.compress_pdf(src)
            dl_name = stem + "_compressed.pdf"
        elif ctype == "image_to_pdf":
            out = cv.image_to_pdf(src)
            dl_name = stem + ".pdf"
        elif ctype == "image_to_jpg":
            out = cv.image_convert(src, "jpg")
            dl_name = stem + ".jpg"
        elif ctype == "image_to_png":
            out = cv.image_convert(src, "png")
            dl_name = stem + ".png"
        elif ctype == "image_to_webp":
            out = cv.image_convert(src, "webp")
            dl_name = stem + ".webp"
        elif ctype == "optimize_whatsapp":
            out = cv.optimize_image(src, "whatsapp")
            dl_name = stem + "_whatsapp.jpg"
        elif ctype == "optimize_email":
            out = cv.optimize_image(src, "email")
            dl_name = stem + "_email.jpg"
        elif ctype == "ocr_to_text":
            out = cv.ocr_to_text(src, is_pdf=(doc.category == "pdf"))
            dl_name = stem + ".txt"
        elif ctype == "ocr_to_word":
            out = cv.ocr_to_word(src, is_pdf=(doc.category == "pdf"))
            dl_name = stem + "_ocr.docx"
        else:
            return jsonify({"ok": False, "error": f"Conversión desconocida: {ctype}"}), 400

        ext = Path(out).suffix.lstrip(".")
        mimetype = MIME.get(ext, "application/octet-stream")

        def stream_and_delete():
            try:
                with open(out, "rb") as f:
                    yield from f
            finally:
                try:
                    os.remove(out)
                except OSError:
                    pass

        from flask import Response
        resp = Response(stream_and_delete(), mimetype=mimetype)
        resp.headers["Content-Disposition"] = f'attachment; filename="{dl_name}"'
        return resp

    except Exception as e:
        return jsonify({"ok": False, "error": str(e)}), 500


@bp.route("/merge", methods=["POST"])
def merge():
    from . import conversions as cv
    data = request.get_json(silent=True) or {}
    ids = data.get("ids", [])
    name = data.get("name", "combinado.pdf").strip() or "combinado.pdf"
    if not name.lower().endswith(".pdf"):
        name += ".pdf"

    if len(ids) < 2:
        return jsonify({"ok": False, "error": "Selecciona al menos 2 archivos."}), 400

    docs = [Document.query.get_or_404(i) for i in ids]
    paths = [d.filepath for d in docs]

    try:
        out = cv.merge_to_pdf(paths)
    except Exception as e:
        return jsonify({"ok": False, "error": str(e)}), 500

    def stream_and_delete():
        try:
            with open(out, "rb") as f:
                yield from f
        finally:
            try:
                os.remove(out)
            except OSError:
                pass

    from flask import Response
    resp = Response(stream_and_delete(), mimetype="application/pdf")
    resp.headers["Content-Disposition"] = f'attachment; filename="{name}"'
    return resp
