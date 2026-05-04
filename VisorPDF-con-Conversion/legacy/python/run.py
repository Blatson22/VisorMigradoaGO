"""Entry point to run the Flask PDF viewer application.

Running ``python run.py`` will start the development server on
``http://127.0.0.1:5000``. In production you would typically use a WSGI
server such as gunicorn (see the provided Dockerfile).
"""

from app import create_app

app = create_app()

if __name__ == "__main__":
    # Enable debug mode when the environment variable FLASK_DEBUG is set
    app.run(host="0.0.0.0", port=5000, debug=True)
