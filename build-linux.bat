@echo off
cd /d "%~dp0"
set GOOS=linux
set GOARCH=amd64
set CGO_ENABLED=0
go build -o payment-center .
if errorlevel 1 (
  echo 编译失败
  exit /b 1
)
echo 编译成功: payment-center
