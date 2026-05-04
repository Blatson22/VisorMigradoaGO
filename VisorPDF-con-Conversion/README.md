# DocVault (Go)

Reimplementación en **Go** del visor de biblioteca de archivos (PDF, imágenes, vídeo, audio, Office, etc.) que antes estaba en Flask. La interfaz (HTML/CSS/JS y pdf.js) se conserva; el servidor usa **chi**, sesiones con cookies para mensajes flash y metadatos en **JSON** (`instance/documents.json`) para no depender de SQLite en despliegues mínimos.

## Características

- Subida múltiple con barra de progreso (XHR), mismo límite de tamaño que antes (10 GB en configuración).
- Listado con búsqueda, filtros por tipo, ordenación y modo selección para **combinar en un PDF**.
- Vista previa por tipo: pdf.js, `<img>`, `<video>`, `<audio>`, texto, Office Online (URL absoluta del archivo), descarga para otros.
- Herramientas de conversión en servidor (dependen de binarios externos; ver más abajo).

## Requisitos para desarrollo

- Go 1.22+
- Opcional pero necesario para cada función concreta:
  - **ffmpeg** — vídeo/audio
  - **pdfcpu** — fusionar, comprimir, imagen→PDF ([pdfcpu.io](https://pdfcpu.io))
  - **pdftoppm** / **pdftotext** — paquete `poppler-utils`
  - **LibreOffice** (`libreoffice` / `soffice`) — PDF→Word
  - **tesseract** (`spa+eng`) — OCR en imágenes
  - **cwebp** — exportar WebP desde la conversión de imágenes

## Ejecución local

```bash
cd /ruta/al/repo
go mod tidy
go run ./cmd/server
```

Por defecto escucha en `:5000`. Variables útiles:

| Variable       | Descripción                                      |
|----------------|--------------------------------------------------|
| `SECRET_KEY`   | Clave para cookies de sesión (mensajes flash).   |
| `INSTANCE_PATH`| Carpeta de datos (por defecto `./instance`).     |
| `LISTEN_ADDR`  | P.ej. `:8080` (por defecto `:5000`).             |

## Docker

```bash
docker build -t docvault-go .
docker run -p 5000:5000 -v docvault-data:/home/appuser/instance docvault-go
```

Instala en la imagen las herramientas más habituales (ffmpeg, poppler, tesseract, LibreOffice, cwebp) y el binario **pdfcpu** compilado en la etapa de build.

## Código legacy (Python / Flask)

La aplicación Flask original está en `legacy/python/` por si necesitas comparar comportamiento o recuperar dependencias de Python.

## Notas de migración

- Los metadatos ya **no** están en SQLite sino en `instance/documents.json`. Para muchos usuarios simultáneos en escritura conviene sustituir la capa `internal/store/jsonstore.go` por PostgreSQL/SQLite cuando lo necesites.
- Las conversiones que en Python usaban PyMuPDF, Pillow o pdf2docx aquí se apoyan en **pdfcpu**, **ffmpeg** y herramientas del sistema; si falta un binario, la API devuelve un error claro en español.
