@echo off
scp "%~dp0payment-center" paymyhub:/www/wwwroot/paymyhub.com/
scp "C:\Users\zzm01\Documents\vbenAdmin\apps\web-antd\dist.zip" paymyhub:/www/wwwroot/paymyhub.com/
ssh paymyhub "cd /www/wwwroot/paymyhub.com && unzip -o dist.zip && pkill -x payment-center; sleep 1; chmod +x payment-center; nohup ./payment-center >> app.log 2>/dev/null &"
