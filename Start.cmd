@echo off
cd /d "%~dp0"
if not exist Luma.exe call build.cmd
if not exist Luma.exe (pause & exit /b 1)
Luma.exe
if errorlevel 1 pause
