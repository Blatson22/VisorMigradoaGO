"""Flask application factory for the PDF viewer project.

The factory pattern makes it easy to create multiple instances of the app
with different configurations (development, production, testing, etc.).
"""

import os
from flask import Flask
from flask_sqlalchemy import SQLAlchemy
from dotenv import load_dotenv
from flask_cors import CORS

# Load environment variables from a .env file if present
load_dotenv()

db = SQLAlchemy()


def create_app():
    """Create and configure the Flask application.

    Returns
    -------
    Flask
        Configured Flask application instance.
    """
    app = Flask(__name__, instance_relative_config=True, static_folder='static')
    CORS(app)

    # Default configuration
    app.config.from_mapping(
        SECRET_KEY=os.getenv("SECRET_KEY", "dev"),
        UPLOAD_FOLDER=os.path.join(app.instance_path, "uploads"),
        MAX_CONTENT_LENGTH=10 * 1024 * 1024 * 1024,  # 10 GB limit
        SQLALCHEMY_DATABASE_URI="sqlite:///" + os.path.join(app.instance_path, "app.db"),
        SQLALCHEMY_TRACK_MODIFICATIONS=False,
    )

    # Ensure the instance folder exists
    try:
        os.makedirs(app.instance_path, exist_ok=True)
        os.makedirs(app.config["UPLOAD_FOLDER"], exist_ok=True)
    except OSError as e:
        raise RuntimeError(f"Unable to create instance directories: {e}")

    # Initialize extensions
    db.init_app(app)

    # Register blueprints / routes
    from . import routes
    app.register_blueprint(routes.bp)

    # Create database tables if they do not exist
    with app.app_context():
        db.create_all()

    return app
