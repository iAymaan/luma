# Luma for Mac · Preview

## التشغيل

فك الضغط، ثم افتح **Luma**. سيظهر رابط محلي في Terminal ويفتح المتصفح تلقائيًا. اترك النافذة مفتوحة، واضغط Control+C لإيقاف البرنامج. انتظر انتهاء الفهرسة الأولى. استخدم ⌘K للبحث، واضغط Enter لإظهار النتيجة في Finder.

يفهرس البرنامج مجلد المستخدم والتطبيقات التي تسمح صلاحياتك بقراءتها. يمكنك تحديد مجلدات أخرى من Terminal. لا يقرأ محتوى المستندات. البحث الذكي يصنّف نوع الملف ويفسّر أوصاف الحجم والوقت محليًا.

لتجربة السرعة افتح **Compare.command** واختَر مجلدًا ثابتًا يحتوي ملفات متنوعة سبق أن فهرسها Spotlight. النتيجة تظهر في Terminal. المقارنة تخص البحث بالاسم بعد الفهرسة فقط. إذا ظهر INCONCLUSIVE فلا تكفي العينة للحكم. هذه نسخة تجريبية لم تُختبر على جهاز ماك فعلي ولم تحصل على توثيق Apple.

## Run

Unzip the universal package on macOS 13 or later (Apple Silicon or Intel). Open **Luma** in Finder or run the following commands from the extracted directory. The executable has no external runtime requirement. It is not Developer ID signed or notarized. macOS may prevent launch. Review the source and build locally if preferred.

~~~sh
./Luma
# Or limit the index to selected locations
./Luma "$HOME/Documents" "$HOME/Downloads"
~~~

The browser connects to a random loopback port. Leave the Terminal session running. Control+C stops it. The default roots are your home folder and /Applications. Scanning can trigger folder access prompts. Only grant access to locations you want searched. Symlink targets are not followed during traversal. Names, parent paths, dates and sizes stay in memory. No file contents or online AI services are used.

Results appear after the initial scan. An in-memory trigram index speeds up selective searches at the cost of RAM. Very common and short terms can require a full scan. Use the refresh button after changing files. A background check samples directory timestamps and schedules a rebuild on change after 90 seconds. Updates may be delayed, and edits without a directory timestamp change require manual refresh. A refresh temporarily keeps the previous snapshot alive. Start with a smaller folder if memory is limited.

## Compare with Spotlight

Open **Compare.command** or run the benchmark from Terminal with one local folder that Spotlight already indexes.

~~~sh
./Luma -benchmark "$HOME/Documents"
~~~

- The benchmark reads metadata without creating or modifying test files. It prints aggregate measurements and test numbers without listing sampled names.
- It builds an independent Luma index for that folder, then tests up to 12 case-insensitive filename substrings derived from common terms and existing names. The normal browser search also includes parent paths and optional smart filters.
- Each term has one warm-up and 21 timed pairs in alternating order. Luma collects and ranks all filename hits. Spotlight uses native synchronous CoreServices MDQuery with kMDItemFSName. Timing covers Spotlight execution and count, excluding query construction and extracting paths for verification. No subprocess launch time is charged. Browser input delay, rendering, Finder and Spotlight UI latency are excluded.
- The benchmark compares complete Unicode-normalized paths every round and excludes changed or differing results. p50 is median latency and p95 is the 95th percentile. Lower values are faster. The summary requires at least five comparable terms, zero skipped entries, matching results on every term and wins at both percentiles for every term before reporting a Luma win. This is an exploratory local comparison, not a universal speed claim.
- Hidden items, cloud files, privacy exclusions or indexing delays can cause mismatches. Choose another folder if results are inconclusive.

## Build from the source repository on macOS

The code is MIT licensed. Go 1.26+ is required to build. Dependencies are pinned in go.mod and go.sum. From the repository root, enter the `macos/` directory before building.

~~~sh
cd macos
go mod verify
go test ./...
go test -bench=BenchmarkSearch -benchmem .
CGO_ENABLED=0 go build -trimpath -o Luma .
chmod +x Compare.command
./Luma
~~~

The browser UI is shared with Windows. The Go code handles the Mac server, scanner, Finder integration and benchmark. The synthetic Go benchmark uses 500,000 generated names and does not measure Spotlight. The preview binaries were cross-compiled on Windows. macOS launch, permissions, Finder and native metadata integration still require testing on hardware.
