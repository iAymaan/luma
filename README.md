# Luma

بحث محلي في أسماء الملفات والمجلدات ومساراتها على ويندوز، بواجهة متصفح عربية وإنجليزية. شغّل **Start.cmd** بعد فك الضغط، وسيب نافذة التشغيل مفتوحة. اضغط Ctrl+C فيها لإيقاف الخدمة. أول تشغيل من المصدر بيبني البرنامج تلقائيًا.

جرّب **صور امبارح** أو **ملفات PDF أكبر من 5 ميجا** أو **فيديوهات آخر شهر**. اضغط على زر البحث الذكي لإيقاف تفسير الكلمات والبحث بالاسم مباشرة. اختار القرص من القائمة واضغط عليه مرة ثانية لإلغاء التحديد. الضغط مرتين على نتيجة بيحدد مكانها في مستكشف الملفات.

## Run on Windows x64

Use Windows 10 or 11 with .NET Framework 4.8 and a modern browser. Extract the archive first. Double-click Start.cmd or run these commands in the project directory.

~~~powershell
.\build.cmd
.\Luma.exe
~~~

The executable embeds the whole web client. Rebuild after editing either source file. No package manager, administrator privileges, API keys or model downloads are needed. To limit indexing to one or more local folders, pass paths explicitly.

~~~powershell
.\Luma.exe "$HOME\Documents" "$HOME\Downloads"
~~~

The default scans ready fixed drives. The console prints a loopback URL with a random port. Keep that window open. Closing the browser alone leaves the index running. Press Ctrl+C in the console to stop. Do not expose the port through a proxy or tunnel.

## Search

- Ctrl+K focuses search. Arrow keys select a row. Enter or double-click reveals it in Explorer. The copy button copies its full path.
- A space separates required substrings. Matches in names rank above parent path matches. Sort by size or modified date, filter by type and click a drive again to clear it.
- Try **photos yesterday**, **videos last week**, **pdf over 5 MB** or **Excel budget**. Last week and last month mean rolling 7 and 30 days from local midnight.
- Smart mode uses a small nearest-neighbour classifier over character bigrams and trigrams with built-in Arabic and English examples. Rules parse sizes and dates. Unknown words remain filename terms. Disable smart mode for literal terms. This version has no generative model or file-content search.
- Results start at 100 rows. Load more up to 2,000, then narrow your query.

## Implementation and limits

Luma.cs enumerates metadata with Win32, keeps an in-memory index and watches changes with FileSystemWatcher. Bit masks discard unlikely candidates before a substring check. Results stream into a bounded ranked set. index.html contains the UI, query model and styles. No cloud requests, telemetry or on-disk index. Local processes running as your account may access the service. Avoid running elevated.

The index rebuilds on each launch. Initial results can be incomplete. Permission errors and inaccessible directories are counted as skipped. Directory reparse points are listed without traversing them. Removable and network drives are outside the default scan. Heavy changes can overflow the watcher. Use refresh to rescan, or restart after changing drives. Some long paths may be indexed but cannot be revealed by Explorer. Memory and query cost grow with the index.

The time in the footer measures server search only. It excludes browser rendering, network overhead and the 65 ms typing delay. No performance comparison with Everything has been established.

## Tests and contributions

Run **node test.cjs** after building with Node.js 18+ installed. Tests use a temporary directory and no third-party packages. They check origin rejection, Arabic queries, filters, file changes and refresh. Node is only needed for testing.

Please use synthetic paths when reporting issues. Keep personal filenames, screenshots and local indexes out of public commits.

Released under the MIT License.
