#!/usr/bin/env bash
# Linux amd64 release host. Python is used only to extract build inputs.
set -euo pipefail
[[ ${GITHUB_REF_NAME:?} =~ ^ocr-[0-9]+\.[0-9]+\.[0-9]+$ ]]
tmp=$(mktemp -d)
out="$RUNNER_TEMP/ocr-assets"
mkdir "$out"
echo 'Extract shared models and dictionary'
export PIP_TIMEOUT=30 PIP_RETRIES=2
timeout 120 python3 -m pip install --target "$tmp/deps" --only-binary=:all: rapidocr==3.10.1 onnx
PYTHONPATH="$tmp/deps" python3 - "$tmp" <<'PY'
import json, pathlib, shutil, sys, onnx
p = pathlib.Path(sys.argv[1])
for part in ('det','rec'):
    shutil.copy(p/'deps/rapidocr/models'/f'PP-OCRv6_{part}_small.onnx',p/f'{part}.onnx')
metadata = onnx.load(p/'rec.onnx').metadata_props
chars = next(item.value for item in metadata if item.key=='character').splitlines()
(p/'chars.json').write_text(json.dumps(chars))
PY
go build -o "$tmp/pack" ./internal/ocrbundle/cmd/pack
for platform in linux windows; do
  if [[ $platform == linux ]]; then
    cc=gcc; suffix=''; lib=libonnxruntime.so; platform_id=manylinux_2_28_x86_64
  else
    cc=x86_64-w64-mingw32-gcc; suffix=.exe; lib=onnxruntime.dll; platform_id=win_amd64
  fi
  echo "Download $platform runtime"
  timeout 60 python3 -m pip download --no-deps --only-binary=:all: --python-version 313 --platform "$platform_id" --dest "$tmp/$platform" onnxruntime==1.32.0
  unzip -p "$tmp/$platform/"*.whl "onnxruntime/capi/$lib*" > "$tmp/$lib"
  echo "Compile $platform worker"
  GOOS=$platform GOARCH=amd64 CGO_ENABLED=1 CC=$cc timeout 120 go build -C tools/ocr_native -trimpath -ldflags='-s -w' -o "$tmp/cover-ocr$suffix" .
  "$tmp/pack" "$tmp" "$out" "$GITHUB_REF_NAME" "$platform" 2>"$out/ocr-$platform-amd64.sha256"
  (cd "$out" && sha256sum -c "ocr-$platform-amd64.sha256")
done
