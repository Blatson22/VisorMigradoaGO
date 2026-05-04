from datetime import datetime
import os
from . import db

FILE_CATEGORIES = {
    'pdf':  'pdf',
    'jpg': 'image', 'jpeg': 'image', 'png': 'image', 'gif': 'image',
    'webp': 'image', 'svg': 'image', 'bmp': 'image', 'ico': 'image',
    'mp4': 'video', 'webm': 'video', 'mov': 'video', 'avi': 'video', 'mkv': 'video',
    'mp3': 'audio', 'wav': 'audio', 'ogg': 'audio', 'flac': 'audio', 'aac': 'audio', 'm4a': 'audio',
    'txt': 'text', 'md': 'text', 'csv': 'text', 'json': 'text',
    'xml': 'text', 'yaml': 'text', 'yml': 'text', 'log': 'text',
    'doc': 'office', 'docx': 'office', 'xls': 'office', 'xlsx': 'office',
    'ppt': 'office', 'pptx': 'office', 'odt': 'office', 'ods': 'office', 'odp': 'office',
    'zip': 'archive', 'rar': 'archive', 'tar': 'archive', 'gz': 'archive', '7z': 'archive',
}


class Document(db.Model):
    __tablename__ = "documents"

    id          = db.Column(db.Integer, primary_key=True)
    filename    = db.Column(db.String(255), nullable=False)
    filepath    = db.Column(db.String(1024), nullable=False, unique=True)
    upload_date = db.Column(db.DateTime, default=datetime.utcnow, nullable=False)
    size        = db.Column(db.Integer, nullable=False)

    def __repr__(self):
        return f"<Document {self.filename}>"

    @property
    def extension(self):
        return self.filename.rsplit('.', 1)[-1].lower() if '.' in self.filename else ''

    @property
    def category(self):
        return FILE_CATEGORIES.get(self.extension, 'other')

    @property
    def url(self):
        return f"/files/{self.filename}"
