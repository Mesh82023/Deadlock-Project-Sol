@echo off
rem Starts files\project_sol.ps1 in uninstall mode. Open that file in Notepad to see what it does.
rem "-ExecutionPolicy Bypass" lets Windows run that script this one time. It doesn't change any setting on your PC.
if not exist "%~dp0files\project_sol.ps1" (
    echo The files folder is missing. Right-click the zip, choose Extract All, and run Uninstall.bat from the new folder.
    pause
    exit /b 1
)
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0files\project_sol.ps1" -Uninstall
pause
