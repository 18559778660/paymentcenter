@echo off
cd /d "%~dp0"

echo [1/4] 停止旧进程
ssh -n paymyhub "pkill -x payment-center; sleep 1"

echo [2/4] 上传后端
scp "%~dp0payment-center" paymyhub:/www/wwwroot/paymyhub.com/
if errorlevel 1 (
  echo 后端上传失败
  exit /b 1
)

echo [3/4] 上传前端
scp "C:\Users\zzm01\Documents\vbenAdmin\apps\web-antd\dist.zip" paymyhub:/www/wwwroot/paymyhub.com/
if errorlevel 1 (
  echo 前端上传失败
  exit /b 1
)

echo [4/4] 解压并启动
ssh -n paymyhub "cd /www/wwwroot/paymyhub.com && unzip -qo dist.zip && chmod +x payment-center && setsid ./payment-center >> app.log 2>&1 < /dev/null & sleep 1; pgrep -ax payment-center; exit 0"
if errorlevel 1 (
  echo 启动失败
  exit /b 1
)

echo 完成
exit /b 0
