<p align="center"><img src="docs/brand/curveping-logo-light.png" alt="curveping" width="560"></p>

🌐 [English](README.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · **العربية** · [Français](README.fr.md) · [Русский](README.ru.md)

<div dir="rtl">

> ### أداة لقياس زمن استجابة الشبكة على غرار SmokePing.
> **حزمة واحدة، SQLite مدمج، واجهة ويب — نزّلها وفكّها وشغّلها.**
>
> *🚫 لا Perl. لا RRDtool. لا خادم ويب. لا ملفات إعدادات.*

<br>

### ▶ [جرّب العرض الحي (للقراءة فقط، بيانات محاكاة)](https://route66traffic66-star.github.io/curveping/)

<br>

<a href="https://route66traffic66-star.github.io/curveping/"><img alt="curveping — a SmokePing-like network latency tool. One binary, embedded SQLite, Web UI." src="docs/images/curveping-dashboard.png" width="1376"></a>

## البدء السريع

**الخطوة 1 — نزّله وشغّله** (Linux x86-64، بأمر واحد):

```bash
mkdir -p ~/curveping && cd ~/curveping && curl -L https://github.com/route66traffic66-star/curveping/releases/download/v1.0.0/curveping-v1.0.0-linux-amd64.tar.gz | tar --no-same-owner -xz && ./cping
```

**الخطوة 2 — افتحه.** اذهب إلى <https://localhost:8518>. الشهادة موقّعة
ذاتيًا، لذا يحذّر المتصفح مرة واحدة: تابع رغم ذلك. يوجد هدف تجريبي
(`www.google.com`) جاهز أصلًا، لذا يظهر أول رسم بياني خلال دقيقة. لا يوجد
تسجيل دخول بعد — أي شخص يصل إلى المنفذ يستطيع المشاهدة، وهذا مناسب
لتجربة أولى. كما تطبع الطرفية الأسطر الدقيقة للخطوتين التاليتين، فيمكنك
نسخها من هناك.

**الخطوة 3 — عيّن تسجيل دخول.** أوقف curveping بـ Ctrl-C وشغّله باسم
مستخدم وكلمة مرور. اختر كلمة مرورك الخاصة — `change-me` مجرد مثال:

```bash
./cping user=admin passwd=change-me
```

**الخطوة 4 — أضف أهدافك الخاصة.** سجّل الدخول كمشرف، انقر
**✎ targets**، وأضف أهدافك. المشرف المسجّل دخوله يستطيع دائمًا تغيير
الأهداف — لا يوجد مفتاح تحرير منفصل ولا حاجة لإعادة التشغيل لجعل الصفحة
للقراءة فقط. بدلًا من ذلك، في **الإعدادات ← الحسابات**، أنشئ **حسابات
للقراءة فقط** لمن يشاهد فقط، وحسابات مشرف لمن يغيّر الأشياء. تُحفظ هذه
الحسابات في `data/users.json` (بصمات كلمات المرور فقط). وإن لم يوجد
تسجيل دخول بعد، يمكن إنشاء أول حساب مشرف من الجهاز الذي يعمل عليه
curveping نفسه (`https://localhost:8518`، **الإعدادات ← الحسابات**) —
أبدًا من الشبكة. نسيت كلمة مرور `passwd=`؟ لا تُحفظ — شغّله مجددًا
بكلمة جديدة. وكلمة مرور حساب الويب يعيد تعيينها مشرف آخر في
**الإعدادات ← الحسابات** — أو دون اتصال، مع إيقاف curveping:
`./cping reset-password USERNAME` من مجلد التثبيت.

أو باستخدام Docker (amd64 / arm64 / armv7) — تنطبق الخطوات نفسها؛
الكلمات بعد اسم الصورة هي كلمات curveping نفسه، لذا أضف تسجيل دخول في
النهاية عند وصولك إلى تلك الخطوة:

```bash
docker build -t curveping https://github.com/route66traffic66-star/curveping.git#main
docker run -d --name curveping --restart unless-stopped -p 8518:8518 -v curveping_data:/data curveping
```

> يبني الأمر الأول الصورة من الشيفرة الحالية. لم تعد صورة Docker Hub تُحدَّث (تبقى على curveping 1.5.1)، فلا تستخدمها.

**الإضافات والثقة بوضوح:** افتراضيًا ينفّذ curveping الكود في `probes/` بجانب الملف التنفيذي (وإلا ففي مجلد العمل) — الإضافات الرسمية الخمس في الحزمة وأي شيء آخر تضعه هناك، بالقواعد نفسها. تعمل الإضافة بصلاحيات curveping. يرفض curveping مجلدًا أو ملفًا في `probes/` تستطيع المجموعة أو الآخرون الكتابة فيه، أو يملكه حساب آخر. شغّل مع `--no-probes` للأنواع المدمجة فقط. إضافات DNS وSMTP وSSH سكربتات وتحتاج Python 3.6+ (الموصى به 3.15) وRuby 2.5+ (الموصى به 4.0) وBash 5.0+ (الموصى به 5.3، مع GNU coreutils) على الجهاز؛ بدون واحد منها أو بإصدار قديم تضع الإعدادات ← الإضافات علامة «بيئة تشغيل مفقودة» / «بيئة التشغيل قديمة» مع الإصدارات، ولا يُعرض نوعها. وفي صورة Docker تعمل فقط إضافتا LDAP وtraceroute المترجمتان، للسبب نفسه.

## المراقبة متعددة النقاط

curveping واحد يقيس من مكان واحد. لمراقبة الخدمات نفسها **من عدة
مواقع**، شغّل curveping واحدًا لكل موقع ودع **Zabbix** يجمعها — دون أي
إقران رئيسي/تابع لضبطه: يستعلم Zabbix نقطة نهاية الإحصاءات للقراءة فقط
في كل curveping مرة كل دقيقة ويتولى التجميع ولوحات المعلومات والتنبيه.
**[مثال كامل مفصّل — ثلاثة مواقع، كل خطوة](docs/ZABBIX.md)**.
ولدى curveping أيضًا كتلته الخاصة قائد/تابعون
([كيف تُبنى](docs/CLUSTER.md)): ينسخ التابعون أهداف القائد ويبلّغونه
النتائج، وتُدار الحسابات على القائد وتُزامَن إلى التابعين حيث تكون
للقراءة فقط.

## التشغيل الفعلي

كل ما يلي سطر جاهز — انسخه كما هو مطبوع (مع كلمة مرورك بدل
`change-me`):

| أريد أن… | شغّل |
|---|---|
| أجرّب، دون تسجيل دخول | `./cping` |
| أفرض تسجيل دخول | `./cping user=admin passwd=change-me` |
| عدة مستخدمين | `./cping user=alice,bob passwd=alice-pw,bob-pw` |
| أحرّر الأهداف والحسابات | سجّل الدخول كمشرف في واجهة الويب |
| أحتفظ بـ 30 يومًا من السجل (الافتراضي والأقصى 93) | `./cping --days=30 user=admin passwd=change-me` |
| أستخدم شهادة HTTPS خاصة بي | `./cping --tls-cert=fullchain.pem --tls-key=key.pem user=admin passwd=change-me` أو **الإعدادات ← HTTPS** |
| أستخدم HTTP بدل HTTPS | `./cping --http` |
| أستمع على 127.0.0.1 فقط، عبر HTTP (خلف وكيل) | `./cping --localhost` |
| أشغّله في الخلفية | `nohup ./cping user=admin passwd=change-me >> curveping.log 2>&1 &` |
| أتحقق من إعداد قبل (إعادة) التشغيل: الخيارات، تسجيل الدخول، البيانات، المنفذ، الإضافات | `./cping --check user=admin passwd=change-me` |
| أنشئ رمز Zabbix (وضع الملف 600، لا يُطبع أبدًا) | `./cping --gen-token=zabbix.token` |
| أعرض كل الأوامر | `./cping --help` |

يمكن أن تأتي الوسائط بأي ترتيب؛ والمنفذ دائمًا 8518. كل تشغيل يسجّل
ملخص أمان قصيرًا (أين يستمع، تسجيل الدخول، التحرير، Zabbix،
الإضافات)؛ وأي شيء مكشوف يُعلَّم بـ `!`.

**HTTPS:** يعمل التثبيت الجديد عبر HTTPS بشهادة موقّعة ذاتيًا تتجدد
تلقائيًا. أما التثبيت المُرقّى من 1.0.0 فيبقى على `http://` حتى تفعّل HTTPS من
**الإعدادات ← HTTPS** — انظر [الدليل](docs/GUIDE.md#https).

**المقارنة:** قائمة **COMPARE** أسفل الرسم البياني تُركّب الفترة
السابقة أو أمس أو الأسبوع الماضي كخط وسيط متقطع.

**تصدير / استيراد الأهداف:** ✎ targets ← ⇩ export / ⇧ import… ينقل
قائمة أهداف كملف JSON، مشترك مع pingping — انظر
[الدليل](docs/GUIDE.md#export-and-import) و
[مواصفة الصيغة](docs/targets-format.md).

> **PING يظهر فقدًا بنسبة 100%؟** اسمح بـ ICMP دون امتيازات مرة واحدة:
> `echo 'net.ipv4.ping_group_range = 0 2147483647' | sudo tee /etc/sysctl.d/99-curveping.conf && sudo sysctl --system`
> (أهداف TCP لا تحتاج شيئًا.) خيارات أخرى في
> [الدليل](docs/GUIDE.md#allow-icmp-ping-without-root).

## المزيد

كل ما عدا ذلك موجود في **[الدليل الكامل](docs/GUIDE.md)**:
[المراقبة متعددة النقاط مع Zabbix](docs/ZABBIX.md) ·
[تفاصيل Docker](docs/GUIDE.md#docker) ·
[خدمة systemd](docs/GUIDE.md#run-as-a-systemd-service) ·
[الوكيل العكسي](docs/GUIDE.md#behind-a-reverse-proxy) ·
[إدارة الأهداف](docs/GUIDE.md#managing-targets) ·
[البيانات والنسخ الاحتياطي](docs/GUIDE.md#data-retention-and-backup) ·
[قراءة الرسم البياني](docs/GUIDE.md#reading-the-chart) ·
[الترقية](docs/GUIDE.md#upgrading) ·
[استكشاف الأخطاء](docs/GUIDE.md#troubleshooting) ·
[واجهة HTTP API](docs/API.md) ([OpenAPI 3.1](docs/openapi.yaml)) ·
[البناء من المصدر](docs/GUIDE.md#build-from-source)

🌐 [English / 中文 / Español / Français / Português / Deutsch / Русский / 日本語 / 한국어 / Bahasa Indonesia / Tiếng Việt / العربية / हिन्दी / বাংলা / اردو / Türkçe / ไทย](docs/LANGUAGES.md)

---

رابط صديق: [SmokePing](https://github.com/oetiker/SmokePing) ·
مشروع شقيق: [pingping](https://github.com/route66traffic66-star/pingping) (راسم الاهتزاز نفسه دون cgo) ·
[⭐ Star](https://github.com/route66traffic66-star/curveping) ·
[GitHub Sponsors](https://github.com/sponsors/route66traffic66-star)

الترخيص: Apache 2.0

## تشغيل curveping كخدمة لأشخاص آخرين

`--public-only` (أو `CURVEPING_PUBLIC_ONLY=1`) يجعل curveping يقيس عناوين
الإنترنت العامة فقط. تُرفض عناوين الاسترجاع والخاصة والمحلية الرابط
وNAT على مستوى المشغّل ونطاقات التوثيق وعنوان بيانات السحابة الوصفية
(169.254.169.254)، ويُتحقق من العنوان المتصل به فعليًا، فيُكشف أيضًا
اسمٌ يُحسم إلى عنوان خاص وإعادة ربط DNS وإعادات توجيه HTTP. ولا يمكن
في هذا الوضع تتوقف الإضافات؛ و`--probes` الصريح يُرفض.

</div>
