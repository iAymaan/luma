@echo off
cd /d "%~dp0"
"%WINDIR%\Microsoft.NET\Framework64\v4.0.30319\csc.exe" /nologo /optimize+ /platform:x64 /r:System.Web.Extensions.dll /resource:index.html,index.html /out:Luma.exe Luma.cs
if errorlevel 1 exit /b 1
