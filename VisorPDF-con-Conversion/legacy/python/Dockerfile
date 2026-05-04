# Use the official lightweight Python image.
FROM python:3.11-slim

# Set environment variables for Python to not buffer stdout/stderr and to not write .pyc files.
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1

# Create a non‑root user to run the app (optional but good practice).
RUN useradd --create-home appuser
WORKDIR /home/appuser/app

# Install system dependencies (none required for this simple app) and then the Python requirements.
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# Copy the rest of the application code.
COPY . .

# Change ownership to the non‑root user and switch to it.
RUN chown -R appuser:appuser /home/appuser/app
USER appuser

# Expose the default Flask port.
EXPOSE 5000

# Use gunicorn as the production WSGI server.
CMD ["gunicorn", "-w", "4", "-b", "0.0.0.0:5000", "run:app"]
