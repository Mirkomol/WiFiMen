'use strict';
// "Why is it slow?": each finding code has a sentence and, unless fine, advice.
const WHY = {
  uz: {
    ui: { title: 'Nega sekin?', intro: 'Provayder, modem, Wi-Fi signali, diapazon va kim yuklayotgani tekshiriladi.',
      run: 'Tekshirish', again: 'Qayta tekshirish', running: 'Tekshirilyapti, 30 soniyagacha kuting…', failed: 'Tekshirib bölmadi. WiFiMen ishlab turganini tekshirib, qayta urining.',
      speed: 'Tezlik testi ham (Cloudflare’dan taxminan 24 MB yuklaydi)', plan: 'Tarifingiz, Mbit/s', planHint: 'ixtiyoriy',
      fine: 'Sekinlik sababi topilmadi.', main: 'Eng ehtimolli sabab:', at: time => `${time} holatiga` },
    areas: { provider: 'Provayder', modem: 'Modem', signal: 'Wi-Fi signali', band: 'Diapazon', usage: 'Kim yuklayapti' },
    levels: { ok: 'Joyida', warn: 'E’tibor bering', bad: 'Muammo', unknown: 'Aniqlanmadi' },
    codes: {
      provider_ok: p => [`Internet javob beryapti (${p.ms} ms).`],
      provider_ok_speed: p => [`Internet javob beryapti (${p.ms} ms), testda ${p.speed} Mbit/s. Buni tarifingiz bilan solishtiring.`],
      provider_unknown: () => ['Modem bilan aloqa yöqligi uchun provayderni tekshirib bölmadi.'],
      provider_behind_link: () => ['Modemgacha aloqa yomon bölgani uchun provayderni baholab bölmadi.', 'Avval Wi-Fi aloqasini yaxshilab, qayta tekshiring.'],
      provider_busy: () => ['Tarmoq töla band, shuning uchun provayderni hozir baholab bölmaydi.', 'Yuklash tugagach qayta tekshiring.'],
      no_internet: () => ['Modem ishlayapti, lekin internet yöq.', 'Modemdagi optik (PON) chirog‘ini tekshiring va provayderga qöng‘iroq qiling.'],
      dns: () => ['Sayt nomlari ochilmayapti (DNS).', 'Modemni öchirib yoqing. Takrorlansa provayderga ayting.'],
      loss: p => [`Internetga yölda paketlarning ${p.loss}% yöqolyapti.`, 'Bir necha daqiqadan keyin qayta tekshiring; davom etsa provayderga ayting.'],
      below_plan: p => [`Tezlik ${p.speed} Mbit/s, tarifingiz esa ${p.plan} Mbit/s.`, 'Modemga yaqin joyda qayta tekshiring. Natija ösha bölsa, shu raqamlarni provayderga ayting.'],
      speed_wifi_limit: p => [`Test ${p.speed} Mbit/s körsatdi (tarif ${p.plan}), lekin shu kompyuterning Wi-Fi’i buni cheklayotgan bölishi mumkin.`, '5 GHz tarmog‘iga ulanib, modemga yaqinroqda qayta tekshiring.'],
      latency: p => [`Internet sekin javob beryapti (${p.ms} ms). Öyin va qöng‘iroqlar qotishi mumkin.`, 'Keyinroq qayta tekshiring; doim shunday bölsa provayderga ayting.'],
      speed_failed: () => ['Tezlik testi bajarilmadi.', 'Birozdan keyin qayta urining.'],
      modem_ok: p => [`Modem bemalol ishlayapti: protsessor ${p.cpu}%, xotira ${p.memory}%.`],
      modem_unknown: () => ['Modem holatini öqib bölmadi.'],
      unreachable: () => ['Modem javob bermayapti.', 'Modem yoniqligini va kompyuter uy Wi-Fi’iga ulanganini tekshiring.'],
      overloaded: p => [`Modem zöriqyapti: protsessor ${p.cpu}%, xotira ${p.memory}%.`, 'Modemni öchirib, 30 soniyadan keyin yoqing.'],
      long_uptime: p => [`Modem ${p.days} kundan beri öchirilmagan.`, 'Bir marta öchirib yoqish foydali bölishi mumkin.'],
      signal_ok: p => [`Shu kompyuterda signal yaxshi (${p.rssi} dBm).`],
      link_ok: p => [`Modemgacha aloqa yaxshi (${p.ms} ms).`],
      signal_unknown: () => ['Signalni tekshirib bölmadi.'],
      fair: p => [`Shu kompyuterda signal örtacha (${p.rssi} dBm).`, 'Modemga yaqinroq ötiring yoki orada devor kamroq bölsin.'],
      weak: p => [`Shu kompyuterda signal zaif (${p.rssi} dBm).`, 'Modemga yaqinlashing. Modemni uy markaziga, balandroqqa va ochiq joyga qöying.'],
      unstable: p => [`Modemgacha aloqa beqaror: ${p.ms} ms, yöqotish ${p.loss}%.`, 'Modemga yaqinlashing va 5 GHz tarmog‘ini sinab köring.'],
      band_ok: p => [`Qurilmalar taqsimoti yaxshi: 2.4 GHz’da ${p.slow}, 5 GHz’da ${p.fast}.`],
      band_unknown: () => ['Wi-Fi qurilmalari hali öqilmadi.'],
      crowded: p => [`2.4 GHz tiqilinch: unda ${p.slow} ta qurilma, 5 GHz’da ${p.fast} ta.`, 'Modemga yaqin telefon, televizor va noutbuklarni 5 GHz tarmog‘iga ulang.'],
      neighbors: p => [`Qöshnilarning ${p.n} ta tarmog‘i ham ${p.channel}-kanalda.`, '5 GHz tarmog‘iga öting; u yerda xalaqit kamroq.'],
      this_on_24: () => ['Shu kompyuter 2.4 GHz’da, u 5 GHz’dan sekinroq.', 'Modem yaqin bölsa 5 GHz tarmog‘iga ulaning.'],
      slow_devices: p => [`${p.n} ta qurilma juda sust ulangan va boshqalarni ham sekinlatadi.`, 'Ularni modemga yaqinlashtiring yoki keraksizini öchiring.'],
      calm: p => [`Hozir hech kim köp yuklamayapti (${p.mbps} Mbit/s).`],
      usage_unknown: () => ['Trafik hali ölchanmadi.'],
      saturated_by: (p, name) => [`${name} internetni band qilyapti (jami ${p.mbps} Mbit/s).`, 'Undagi yuklash, yangilanish yoki video’ni töxtating.'],
      saturated: p => [`Tarif töla ishlatilyapti (${p.mbps} Mbit/s), bir nechta qurilma birga yuklayapti.`, 'Katta yuklashlarni keyinroqqa qoldiring.'],
      hog: (p, name) => [`${name} eng köp ishlatyapti (jami ${p.mbps} Mbit/s).`, 'Sekinlik sezilsa, undagi yuklash yoki video’ni töxtatib köring.'],
    },
  },
  ru: {
    ui: { title: 'Почему медленно?', intro: 'Проверяются провайдер, модем, сигнал Wi-Fi, диапазоны и кто качает.',
      run: 'Проверить', again: 'Проверить ещё раз', running: 'Проверяем, это займёт до 30 секунд…', failed: 'Не удалось проверить. Убедитесь, что WiFiMen запущен, и повторите.',
      speed: 'Также измерить скорость (скачает около 24 МБ с Cloudflare)', plan: 'Ваш тариф, Мбит/с', planHint: 'необязательно',
      fine: 'Причин медленной работы не найдено.', main: 'Вероятная причина:', at: time => `по состоянию на ${time}` },
    areas: { provider: 'Провайдер', modem: 'Модем', signal: 'Сигнал Wi-Fi', band: 'Диапазон', usage: 'Кто качает' },
    levels: { ok: 'В порядке', warn: 'Обратите внимание', bad: 'Проблема', unknown: 'Не определено' },
    codes: {
      provider_ok: p => [`Интернет отвечает (${p.ms} мс).`],
      provider_ok_speed: p => [`Интернет отвечает (${p.ms} мс), тест показал ${p.speed} Мбит/с. Сравните с вашим тарифом.`],
      provider_unknown: () => ['Нет связи с модемом, поэтому провайдера проверить не удалось.'],
      provider_behind_link: () => ['Связь до модема плохая, поэтому оценить провайдера не удалось.', 'Сначала наладьте Wi-Fi и проверьте снова.'],
      provider_busy: () => ['Канал полностью занят, оценить провайдера сейчас нельзя.', 'Повторите, когда загрузка закончится.'],
      no_internet: () => ['Модем работает, но интернета нет.', 'Проверьте оптический индикатор (PON) на модеме и позвоните провайдеру.'],
      dns: () => ['Не открываются имена сайтов (DNS).', 'Перезагрузите модем. Если повторится, сообщите провайдеру.'],
      loss: p => [`По пути в интернет теряется ${p.loss}% пакетов.`, 'Проверьте ещё раз через несколько минут; если не пройдёт, сообщите провайдеру.'],
      below_plan: p => [`Скорость ${p.speed} Мбит/с при тарифе ${p.plan} Мбит/с.`, 'Повторите рядом с модемом. Если так же, назовите эти цифры провайдеру.'],
      speed_wifi_limit: p => [`Тест показал ${p.speed} Мбит/с (тариф ${p.plan}), но ограничивать может Wi-Fi этого компьютера.`, 'Подключитесь к сети 5 ГГц и повторите ближе к модему.'],
      latency: p => [`Интернет отвечает медленно (${p.ms} мс). Игры и звонки могут подвисать.`, 'Проверьте позже; если так всегда, сообщите провайдеру.'],
      speed_failed: () => ['Тест скорости не выполнился.', 'Повторите чуть позже.'],
      modem_ok: p => [`Модем справляется: процессор ${p.cpu}%, память ${p.memory}%.`],
      modem_unknown: () => ['Не удалось прочитать состояние модема.'],
      unreachable: () => ['Модем не отвечает.', 'Проверьте, включён ли модем и подключён ли компьютер к домашнему Wi-Fi.'],
      overloaded: p => [`Модем перегружен: процессор ${p.cpu}%, память ${p.memory}%.`, 'Выключите модем и включите через 30 секунд.'],
      long_uptime: p => [`Модем не перезагружали ${p.days} дн.`, 'Перезагрузка может помочь.'],
      signal_ok: p => [`Сигнал на этом компьютере хороший (${p.rssi} дБм).`],
      link_ok: p => [`Связь до модема хорошая (${p.ms} мс).`],
      signal_unknown: () => ['Сигнал проверить не удалось.'],
      fair: p => [`Сигнал на этом компьютере средний (${p.rssi} дБм).`, 'Сядьте ближе к модему, чтобы между вами было меньше стен.'],
      weak: p => [`Сигнал на этом компьютере слабый (${p.rssi} дБм).`, 'Подойдите ближе. Поставьте модем в центре квартиры, повыше и открыто.'],
      unstable: p => [`Связь до модема нестабильна: ${p.ms} мс, потери ${p.loss}%.`, 'Подойдите ближе к модему и попробуйте сеть 5 ГГц.'],
      band_ok: p => [`Устройства распределены хорошо: 2.4 ГГц — ${p.slow}, 5 ГГц — ${p.fast}.`],
      band_unknown: () => ['Устройства Wi-Fi ещё не прочитаны.'],
      crowded: p => [`В 2.4 ГГц тесно: там ${p.slow} устройств, а в 5 ГГц ${p.fast}.`, 'Телефоны, телевизор и ноутбуки рядом с модемом подключите к сети 5 ГГц.'],
      neighbors: p => [`Ещё ${p.n} соседских сетей на ${p.channel}-м канале.`, 'Перейдите на сеть 5 ГГц, там меньше помех.'],
      this_on_24: () => ['Этот компьютер в 2.4 ГГц, а это медленнее, чем 5 ГГц.', 'Если модем рядом, подключитесь к сети 5 ГГц.'],
      slow_devices: p => [`${p.n} устройства подключены очень слабо и тормозят остальных.`, 'Переставьте их ближе к модему или отключите лишние.'],
      calm: p => [`Сейчас никто много не качает (${p.mbps} Мбит/с).`],
      usage_unknown: () => ['Трафик ещё не измерен.'],
      saturated_by: (p, name) => [`${name} занимает весь интернет (всего ${p.mbps} Мбит/с).`, 'Остановите на нём загрузку, обновление или видео.'],
      saturated: p => [`Тариф загружен полностью (${p.mbps} Мбит/с), качают несколько устройств.`, 'Отложите большие загрузки.'],
      hog: (p, name) => [`${name} использует больше всех (всего ${p.mbps} Мбит/с).`, 'Если тормозит, остановите на нём загрузку или видео.'],
    },
  },
  en: {
    ui: { title: 'Why is it slow?', intro: 'Checks the provider, the modem, the Wi-Fi signal, the bands and who is downloading.',
      run: 'Check', again: 'Check again', running: 'Checking, this takes up to 30 seconds…', failed: 'The check failed. Make sure WiFiMen is running and try again.',
      speed: 'Also test the speed (downloads about 24 MB from Cloudflare)', plan: 'Your plan, Mbit/s', planHint: 'optional',
      fine: 'No cause of slowness found.', main: 'Most likely cause:', at: time => `as of ${time}` },
    areas: { provider: 'Provider', modem: 'Modem', signal: 'Wi-Fi signal', band: 'Band', usage: 'Who is downloading' },
    levels: { ok: 'Fine', warn: 'Worth a look', bad: 'Problem', unknown: 'Not known' },
    codes: {
      provider_ok: p => [`The internet is answering (${p.ms} ms).`],
      provider_ok_speed: p => [`The internet is answering (${p.ms} ms); the test showed ${p.speed} Mbit/s. Compare that with your plan.`],
      provider_unknown: () => ['The modem is out of reach, so the provider could not be checked.'],
      provider_behind_link: () => ['The link to the modem is poor, so the provider could not be judged.', 'Fix the Wi-Fi link first, then check again.'],
      provider_busy: () => ['The line is full, so the provider cannot be judged right now.', 'Check again when the download finishes.'],
      no_internet: () => ['The modem works but there is no internet.', 'Look at the optical (PON) light on the modem and call your provider.'],
      dns: () => ['Website names are not resolving (DNS).', 'Restart the modem. If it happens again, tell your provider.'],
      loss: p => [`${p.loss}% of packets are lost on the way to the internet.`, 'Check again in a few minutes; if it stays, tell your provider.'],
      below_plan: p => [`The speed is ${p.speed} Mbit/s but your plan is ${p.plan} Mbit/s.`, 'Test again next to the modem. If it is the same, give your provider these numbers.'],
      speed_wifi_limit: p => [`The test showed ${p.speed} Mbit/s (plan ${p.plan}), but this computer’s Wi-Fi may be the limit.`, 'Join the 5 GHz network and test again closer to the modem.'],
      latency: p => [`The internet answers slowly (${p.ms} ms). Games and calls may stutter.`, 'Check later; if it is always like this, tell your provider.'],
      speed_failed: () => ['The speed test did not run.', 'Try again in a moment.'],
      modem_ok: p => [`The modem is coping: processor ${p.cpu}%, memory ${p.memory}%.`],
      modem_unknown: () => ['The modem’s condition could not be read.'],
      unreachable: () => ['The modem is not answering.', 'Check that it is on and this computer is on your home Wi-Fi.'],
      overloaded: p => [`The modem is overloaded: processor ${p.cpu}%, memory ${p.memory}%.`, 'Switch it off and back on after 30 seconds.'],
      long_uptime: p => [`The modem has not been restarted for ${p.days} days.`, 'Restarting it once may help.'],
      signal_ok: p => [`This computer has a good signal (${p.rssi} dBm).`],
      link_ok: p => [`The link to the modem is good (${p.ms} ms).`],
      signal_unknown: () => ['The signal could not be checked.'],
      fair: p => [`This computer’s signal is fair (${p.rssi} dBm).`, 'Sit closer to the modem, with fewer walls in between.'],
      weak: p => [`This computer’s signal is weak (${p.rssi} dBm).`, 'Move closer. Put the modem centrally, high up and in the open.'],
      unstable: p => [`The link to the modem is unsteady: ${p.ms} ms, ${p.loss}% lost.`, 'Move closer to the modem and try the 5 GHz network.'],
      band_ok: p => [`Devices are spread well: ${p.slow} on 2.4 GHz, ${p.fast} on 5 GHz.`],
      band_unknown: () => ['Wi-Fi devices have not been read yet.'],
      crowded: p => [`2.4 GHz is crowded: ${p.slow} devices there, ${p.fast} on 5 GHz.`, 'Move phones, TV and laptops near the modem to the 5 GHz network.'],
      neighbors: p => [`${p.n} neighbouring networks also use channel ${p.channel}.`, 'Switch to the 5 GHz network, which has less interference.'],
      this_on_24: () => ['This computer is on 2.4 GHz, which is slower than 5 GHz.', 'If the modem is near, join the 5 GHz network.'],
      slow_devices: p => [`${p.n} devices have a very weak link and slow the others down.`, 'Move them closer to the modem or switch off the ones you do not need.'],
      calm: p => [`Nobody is downloading much right now (${p.mbps} Mbit/s).`],
      usage_unknown: () => ['Traffic has not been measured yet.'],
      saturated_by: (p, name) => [`${name} is filling the line (${p.mbps} Mbit/s in total).`, 'Pause the download, update or video on it.'],
      saturated: p => [`Your plan is fully used (${p.mbps} Mbit/s) by several devices together.`, 'Leave large downloads for later.'],
      hog: (p, name) => [`${name} is using the most (${p.mbps} Mbit/s in total).`, 'If things feel slow, pause the download or video on it.'],
    },
  },
};

let report = null, checking = false, checkFailed = false;

// renderWhy draws the section in the current language. name turns a MAC into a
// device label.
function renderWhy(lang, name) {
  const w = WHY[lang], ui = w.ui, byId = id => document.getElementById(id);
  byId('whyTitle').textContent = ui.title;
  byId('whyIntro').textContent = ui.intro;
  byId('speedLabel').textContent = ui.speed;
  byId('planLabel').textContent = ui.plan;
  byId('plan').placeholder = ui.planHint;
  byId('check').textContent = report ? ui.again : ui.run;
  byId('check').disabled = checking;
  byId('whyStatus').textContent = checking ? ui.running : checkFailed ? ui.failed : report ? ui.at(new Date(report.at).toLocaleTimeString(I18N[lang].locale)) : '';

  const words = f => w.codes[f.code](f.params ?? {}, f.params?.mac ? name(f.params.mac) : '').map(plain);
  byId('verdict').hidden = !report || checking;
  byId('findings').hidden = !report || checking;
  if (!report || checking) return;

  const v = report.verdict;
  byId('verdict').className = v ? v.level : 'ok';
  byId('verdict').textContent = v ? `${ui.main} ${words(v)[0]} ${words(v)[1] ?? ''}` : ui.fine;
  byId('findings').replaceChildren(...report.findings.map(f => {
    const [text, advice] = words(f);
    const row = document.createElement('li');
    row.className = f.level;
    for (const [tag, cls, content] of [['b', 'area', w.areas[f.area]], ['span', 'level', w.levels[f.level]], ['p', 'text', text], ['p', 'advice', advice]]) {
      if (!content) continue;
      const node = document.createElement(tag);
      node.className = cls;
      node.textContent = content;
      row.append(node);
    }
    return row;
  }));
}

// initWhy wires the form; redraw is called whenever the state changes.
async function initWhy(redraw) {
  const plan = document.getElementById('plan');
  const json = (method, body) => ({ method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  document.getElementById('whyForm').addEventListener('submit', async e => {
    e.preventDefault();
    checking = true;
    checkFailed = false;
    redraw();
    try {
      const saved = await fetch('/api/settings', json('PUT', { plan: Number(plan.value) || 0 }));
      if (!saved.ok) throw new Error(saved.status);
      const res = await fetch('/api/diagnose', json('POST', { speed: document.getElementById('speed').checked }));
      if (!res.ok) throw new Error(res.status);
      report = { ...await res.json(), at: Date.now() };
    } catch {
      report = null;
      checkFailed = true;
    }
    checking = false;
    redraw();
  });
  const res = await fetch('/api/settings').catch(() => null);
  if (res?.ok) plan.value = (await res.json()).plan || '';
}
