@echo off
ssh paymyhub "pkill -x payment-center; sleep 1"
scp "%~dp0payment-center" paymyhub:/www/wwwroot/paymyhub.com/
if errorlevel 1 (
  echo 后端上传失败
  exit /b 1
)
scp "C:\Users\zzm01\Documents\vbenAdmin\apps\web-antd\dist.zip" paymyhub:/www/wwwroot/paymyhub.com/
ssh paymyhub "cd /www/wwwroot/paymyhub.com && unzip -o dist.zip && chmod +x payment-center && nohup ./payment-center >> app.log 2>/dev/null &"
