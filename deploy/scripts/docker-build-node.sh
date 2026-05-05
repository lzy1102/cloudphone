#!/bin/sh
set -e
echo "Starting Frontend build..."
cd /app
npm install --registry=https://registry.npmmirror.com
npx vite build
echo "Build complete!"
ls -lh /output/dist/
