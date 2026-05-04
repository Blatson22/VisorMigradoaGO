# DocVault

Personal document library built with Flask + SQLAlchemy (SQLite).

## Stack
- **Backend**: Python Flask, SQLAlchemy (SQLite), Werkzeug
- **Frontend**: Vanilla JS, custom dark-theme CSS (Inter font, indigo/violet palette)
- **File storage**: local `instance/uploads/` directory

## Running
```
python run.py
```
Runs on port 5000.

## Architecture
```
app/
  __init__.py       — app factory, 10 GB upload limit
  models.py         — Document model (filename, filepath, size, upload_date)
                      computed properties: category, extension
  routes.py         — all HTTP routes (index, upload, view, delete, convert, serve_file)
  conversions.py    — file conversion logic (ffmpeg, Pillow, pdf2docx, PyMuPDF, pypdf)
  static/css/styles.css
  static/js/pdf.min.js, pdf.worker.min.js   (PDF.js local copy)
  templates/
    base.html       — navbar, flash messages
    index.html      — library grid, drag-and-drop upload zone, search, filter tabs, sort
    view.html       — per-type viewer + conversion tools panel
instance/
  app.db            — SQLite database
  uploads/          — uploaded files
run.py              — entry point
```

## Key Features
- **All file types** accepted (blocked: exe, bat, sh, cmd, msi, com, vbs, ps1)
- **Multiple file upload** via AJAX with real-time progress bar
- **Up to 10 GB** per upload
- **PDF viewer**: PDF.js with zoom, page nav, all-pages mode, keyboard arrows, page cache + prefetch
- **Video/Audio**: native HTML5 player
- **Image**: inline viewer
- **Text**: syntax-highlighted pre block
- **Office**: Microsoft Office Online iframe embed
- **Search**, **filter by category**, **sort** (date/name/size)

## Conversion Tools (per file type)
Accessible from the "Herramientas de conversión" collapsible panel on any view page.

| Source       | Conversions available                          | Library      |
|--------------|------------------------------------------------|--------------|
| PDF          | → Word (.docx), → Images ZIP (.zip), Compress  | pdf2docx, PyMuPDF, ghostscript |
| Image        | → PDF, → JPG, → PNG, → WebP                    | Pillow       |
| Video        | → MP3, → WAV (audio extraction)               | ffmpeg       |
| Audio        | → MP3, → WAV, → OGG                           | ffmpeg       |

## Dependencies (pip)
Flask, Flask-SQLAlchemy, python-dotenv, flask-cors, Pillow, pdf2docx, pypdf, PyMuPDF (fitz)

## Notes
- ffmpeg 6.1.2 available system-wide via Nix
- Conversions run synchronously, output streamed to download then temp file deleted
- No virtual environment (Replit system pip)
