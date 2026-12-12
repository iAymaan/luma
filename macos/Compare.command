#!/bin/sh
set -eu
cd "$(dirname "$0")"
printf 'Choose an indexed folder in Finder for a local filename benchmark.\n'
folder=$(/usr/bin/osascript -e 'POSIX path of (choose folder with prompt "Choose a stable Spotlight-indexed folder with many files")')
exec ./Luma -benchmark "$folder"
