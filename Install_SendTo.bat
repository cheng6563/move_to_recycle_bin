@echo off
cd /d "%~dp0"

:: 检查执行文件是否存在
if not exist "rm_win.exe" (
    echo [错误] 找不到 rm_win.exe，请确保本脚本和 rm_win.exe 放在同一目录下。
    pause
    exit /b 1
)

:: 设置快捷方式路径 (SendTo 目录)
set "ShortcutPath=%APPDATA%\Microsoft\Windows\SendTo\强制移动到原生回收站.lnk"
:: 目标程序路径
set "TargetPath=%~dp0rm_win.exe"

echo 正在将快捷方式安装到系统的“发送到”菜单...

:: 调用 PowerShell 创建快捷方式
powershell -Command "$wshell = New-Object -ComObject WScript.Shell; $shortcut = $wshell.CreateShortcut('%ShortcutPath%'); $shortcut.TargetPath = '%TargetPath%'; $shortcut.Description = '绕过系统限制，强制将运行中的文件移入回收站'; $shortcut.IconLocation = 'shell32.dll,31'; $shortcut.Save()"

echo.
echo =======================================================
echo ? 安装成功！
echo 现在你可以对着任何文件点击右键 -^>发送到 -^>强制移动到原生回收站
echo =======================================================
echo.
pause
