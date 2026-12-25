FROM python:3.13-slim
WORKDIR /work
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY *.py labels.csv ./
# ONNX Runtime sends usage events to Microsoft by default.
ENV HF_HOME=/data/cache ORT_DISABLE_TELEMETRY=1
USER 65532:65532
ENTRYPOINT ["python"]
