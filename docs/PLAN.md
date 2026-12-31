# WiFiMen — reja

Uy Wi-Fi’ini kuzatish va boshqarish ilovasi: oddiy, vizual, oddiy odam tushunadigan tilda.
Holat: **tasdiqlangan, 1-bosqich** (2026-12-31).

## 1. Kelishilgan qarorlar

| Mavzu | Qaror |
| --- | --- |
| Körinish | Mac ilovasi (menyu satrida tezlik) + telefondan ham ochiladigan web panel |
| Ishlash | Mac fonida; Mac uxlasa tarixda böshliq körinadi |
| Birinchi versiya | Jonli trafik va tarix, «Nega sekin?», begona qurilma va bloklash, Wi-Fi optimizatsiya |
| Modemlar | Asosiy imkoniyatlar har qanday tarmoqda, töliq imkoniyat BT-G710AX’da, boshqalari uchun modul |
| Tillar | Özbek, ingliz, rus |
| Xabarlar | Mac bildirishnomasi + ixtiyoriy Telegram bot |
| Kod | github.com/Mirkomol/WiFiMen, boshidan ochiq |

## 2. Modem nima bera oladi (Vortex BT-G710AX, V4.0.0-240822, faqat öqib tekshirildi)

| Ma’lumot | Manba sahifa | Aniqlik |
| --- | --- | --- |
| Butun uy: yuborilgan va olingan bayt | `/admin/pon-stats.asp` | Aniq. Ikki öqish farqi = hozirgi tezlik |
| Wi-Fi qurilmalari: MAC, paket soni, ulanish tezligi, uyqu holati | `/admin/wlstatbl.asp` (2 diapazon) | Faqat **paket**, bayt emas: qurilma ulushi taxminiy |
| Bloklash | WLAN kirish nazorati, MAC filtr | Yozish hali sinalmagan |
| Wi-Fi sozlamalari (kanal va h.k.) | `wlbasic.asp`, `wladvanced.asp` | Yozish hali sinalmagan |
| Yuklama va ishlash vaqti | `/admin/status.asp` | Aniq |

**Körinmaydigan narsalar** (ilova buni ochiq aytadi):
- qurilma qaysi saytga kiryapti va trafik turi (video, öyin): buning uchun trafik yölida turadigan qurilma kerak;
- sim bilan ulangan qurilmalarning alohida trafigi;
- Mac’ning özidan tashqari qurilmalarda qaysi dastur internet ishlatayotgani.

«Qanday trafik» böyicha birinchi versiyada faqat Mac’ning öz dasturlari körsatiladi.

**Dastlabki kuzatuv:** tekshiruv paytida 11 Wi-Fi qurilmadan 10 tasi bitta diapazonda (menyu böyicha 2.4 GHz) edi. Bu sekinlik sababi bölishi mumkin; diapazon tartibini 1-bosqichda tasdiqlaymiz.

## 3. Arxitektura

Bitta Go dasturi (tashqi xizmat va bulutsiz), web interfeys uning ichiga joylanadi, ustidan yupqa Swift ilovasi.

```
Mac ilovasi (Swift: oyna, menyu satri, bildirishnoma)     Telefon brauzeri
                    \                                        /
                     wifimen (Go): HTTP API + jonli oqim + web UI
                      |            |              |              |
                  yig‘uvchi     tahlil        ombor          xabarlar
                      |        («nega sekin?») (SQLite)     (Mac, Telegram)
                 manbalar (interfeys)
                  ├─ umumiy: qurilma qidirish, ping, DNS, tezlik testi
                  ├─ mac: Wi-Fi signali, atrofdagi kanallar, dasturlar trafigi
                  └─ modem/btg710ax: kirish, statistika, bloklash
```

Modem moduli özida qaysi imkoniyat borligini e’lon qiladi; interfeys yöq narsani körsatmaydi. Yangi modem qöshish = bitta paket yozish.

Ombor: har 5 soniyada jonli ölchov xotirada, daqiqalik yig‘indi diskda 30 kun, kunlik yig‘indi 1 yil.

## 4. Xavfsizlik

- Modem paroli va Telegram tokeni macOS Keychain’da; kodga, logga va repozitoriyga tushmaydi.
- Panel boshida faqat shu Mac’da ochiq. Telefondan kirish alohida yoqiladi va parol talab qiladi.
- Modemga har qanday yozish: tasdiq oynasi, oldingi holatni saqlash, qaytarish tugmasi.
- Öz Mac’ingiz yoki oxirgi ulanish yölini bloklab bölmaydi.
- Modemni qayta tiklash, WAN va parol sozlamalariga ilova tegmaydi.
- Testlardagi namunalarda MAC va seriya raqamlari soxtalashtiriladi.

## 5. Bosqichlar

Har biri ishlaydigan natija bilan tugaydi va GitHub’ga joylanadi.

| # | Bosqich | Tayyor mezoni |
| --- | --- | --- |
| 1 | Poydevor va modemni öqish | Dastur modemga kirib, jami tezlik va qurilmalarni chiqaradi; diapazonlar aniqlangan |
| 2 | Bosh sahifa | Jonli grafik, qurilmalar röyxati (nom berish), tarix, 3 til, yorug‘/qorong‘i |
| 3 | «Nega sekin?» | Provayder / modem / Wi-Fi signali / band diapazon / kimdir yuklayapti: sababi va maslahati |
| 4 | Begona qurilma, bloklash, xabarlar | Yangi qurilmada xabar; bloklash va qaytarish haqiqiy qurilmada sinalgan |
| 5 | Optimizatsiya | Kanal va diapazon tavsiyasi, tasdiq bilan qöllash, oldin/keyin ölchovi |
| 6 | Mac ilovasi va reliz | Örnatiladigan `.app`, README (3 til), skrinshotlar, v0.1.0 |

## 6. Ochiq savollar va xavflar

- Modem kirish sessiyasi ilova va brauzer bir vaqtda kirganda qanday ishlashi noma’lum.
- Sozlama saqlanganda Wi-Fi bir necha soniya uzilishi mumkin: sinovdan oldin ogohlantiriladi.
- macOS atrofdagi Wi-Fi nomlarini körsatish uchun Joylashuv ruxsatini söraydi.
- Litsenziya: MIT (RasPiMen kabi).
