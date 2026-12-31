@echo off
REM c
:: also
setlocal
set NAME=%1
if "%NAME%"=="" goto :end
for %%i in (*.txt) do echo %%i %PATH%
:end
exit /b 0
