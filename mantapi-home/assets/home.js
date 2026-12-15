(() => {
  const $ = selector => document.querySelector(selector);
  const language = $('#language');
  const menu = $('#menu');
  const header = $('.masthead');
  const motion = $('#motion');
  const copyText = $('#copy span');
  const texts = document.querySelectorAll('[data-t]');
  const labels = document.querySelectorAll('[data-label]');
  const en = {code:'EN', pause:'Pause background video', play:'Play background video', copied:'Copied', manual:'Selected — copy manually'};
  texts.forEach(el => { en[el.dataset.t] = el.textContent; });
  labels.forEach(el => { en[el.dataset.label] = el.getAttribute('aria-label'); });
  const languages = {
    en,
    'zh-CN': {
      code:'简中', skip:'跳至正文', nav:'主导航', models:'模型', pricing:'价格', docs:'开发文档', language:'选择语言', login:'登录', menu:'菜单',
      line1:'一个 API，', line2:'接入 GPT 和 Claude', lead:'切换模型，无需更换 SDK 或 API 密钥。', start:'快速接入', sales:'联系销售',
      explore:'浏览模型', pause:'暂停背景视频', play:'播放背景视频', choose:'选择模型',
      modelTitle:'改一行，就能切换模型。', modelText:'选择下方模型，对比请求示例。继续用原来的 OpenAI SDK 和同一个 MantAPI 密钥。',
      copy:'复制', copied:'已复制', manual:'已选中，请手动复制', note:'仅为示例。可用模型以你的账号为准。',
      paths:'企业接入方式', smb:'中小企业', smallTitle:'发起第一次 API 调用', smallText:'目前采用邀请制。申请开通后，使用密钥接入应用，随时查看用量与费用。', access:'申请开通',
      enterprise:'大型企业', largeTitle:'让多个团队统一接入', largeText:'与销售团队确认并发需求、单点登录、审计日志和统一结算方案。', usage:'用量查询'
    },
    ja: {
      code:'JA', skip:'本文へ移動', nav:'メインメニュー', models:'モデル', pricing:'料金', docs:'ドキュメント', language:'言語', login:'ログイン', menu:'メニュー',
      line1:'ひとつの API で、', line2:'GPT と Claude を。', lead:'SDK も API キーもそのままで、モデルを切り替えられます。', start:'利用を始める', sales:'営業に相談',
      explore:'モデルを見る', pause:'アニメーションを停止', play:'アニメーションを再生', choose:'モデルを選択',
      modelTitle:'1 行変えるだけで、別のモデルに。', modelText:'モデルを選んでリクエストの違いを確認できます。OpenAI SDK と API キーはそのまま使えます。',
      copy:'コピー', copied:'コピーしました', manual:'選択しました。手動でコピーしてください', note:'コードは一例です。利用できるモデルはアカウントによって異なります。',
      paths:'導入方法', smb:'中小企業向け', smallTitle:'最初の API リクエストを送る', smallText:'現在は招待制です。キーを取得してアプリに接続すると、使用量と費用を確認できます。', access:'利用を申し込む',
      enterprise:'大企業向け', largeTitle:'全社での導入を計画する', largeText:'必要な処理量、シングルサインオン、監査ログ、一括請求について、営業担当にご相談ください。', usage:'使用量を確認'
    },
    ko: {
      code:'KO', skip:'본문 바로가기', nav:'주요 탐색', models:'모델', pricing:'요금', docs:'개발 문서', language:'언어', login:'로그인', menu:'메뉴',
      line1:'하나의 API로', line2:'GPT와 Claude를.', lead:'SDK와 API 키는 그대로 두고 모델만 바꾸세요.', start:'시작하기', sales:'영업팀 문의',
      explore:'모델 둘러보기', pause:'애니메이션 일시 정지', play:'애니메이션 재생', choose:'모델 선택',
      modelTitle:'한 줄만 바꿔 모델을 전환하세요.', modelText:'모델을 선택해 요청이 어떻게 달라지는지 확인하세요. 기존 OpenAI SDK와 API 키를 그대로 사용합니다.',
      copy:'복사', copied:'복사 완료', manual:'선택했습니다. 직접 복사하세요', note:'예시 코드입니다. 사용 가능한 모델은 계정에 따라 다릅니다.',
      paths:'기업별 도입 방법', smb:'중소기업', smallTitle:'첫 API 요청 보내기', smallText:'현재는 초대제로 운영됩니다. 키를 발급받아 앱에 연결하고 사용량과 비용을 확인하세요.', access:'이용 신청',
      enterprise:'대기업', largeTitle:'전사 도입 계획하기', largeText:'처리량, 통합 로그인, 감사 로그, 통합 결제에 대해 영업팀과 상담하세요.', usage:'사용량 조회'
    },
    es: {
      code:'ES', skip:'Saltar al contenido', nav:'Navegación principal', models:'Modelos', pricing:'Precios', docs:'Documentación', language:'Idioma', login:'Iniciar sesión', menu:'Menú',
      line1:'Una API.', line2:'GPT y Claude.', lead:'Cambia de modelo sin cambiar de SDK ni de clave de API.', start:'Empezar', sales:'Contactar con ventas',
      explore:'Explorar modelos', pause:'Pausar animación', play:'Reproducir animación', choose:'Elegir modelo',
      modelTitle:'Cambia de modelo con una sola línea.', modelText:'Elige un modelo para comparar las solicitudes. Conserva el SDK de OpenAI y la misma clave de API.',
      copy:'Copiar', copied:'Copiado', manual:'Texto seleccionado. Copia manualmente', note:'Ejemplo de uso. Los modelos disponibles dependen de tu cuenta.',
      paths:'Opciones para empresas', smb:'Pequeñas y medianas empresas', smallTitle:'Haz tu primera llamada a la API.', smallText:'El acceso es por invitación. Solicita una clave, conecta tu aplicación y controla los gastos.', access:'Solicitar acceso',
      enterprise:'Grandes empresas', largeTitle:'Planifica el despliegue a gran escala.', largeText:'Consulta con ventas tus requisitos de capacidad, inicio de sesión único, registros de auditoría y facturación consolidada.', usage:'Consultar consumo'
    }
  };
  let current = en;
  function setLocale(code) {
    if (!Object.hasOwn(languages,code)) code = 'en';
    current = languages[code];
    document.documentElement.lang = language.value = code;
    $('#locale-code').textContent = current.code;
    document.title = `MantAPI — ${current.line1} ${current.line2}`;
    texts.forEach(el => { el.textContent = current[el.dataset.t]; });
    labels.forEach(el => el.setAttribute('aria-label', current[el.dataset.label]));
    motion.dataset.play = current.play;
    motion.dataset.pause = current.pause;
    document.dispatchEvent(new Event('languagechange:home'));
  }
  let saved = 'en';
  try { saved = localStorage.getItem('mantapi-language') || 'en'; } catch { /* Private browsing. */ }
  setLocale(saved);
  language.addEventListener('change', () => {
    setLocale(language.value);
    try { localStorage.setItem('mantapi-language',language.value); } catch { /* Session only. */ }
  });

  function setMenu(open) {
    header.classList.toggle('open',open);
    menu.setAttribute('aria-expanded',String(open));
    if (open) $('#main-nav a').focus({preventScroll:true});
  }
  menu.addEventListener('click',() => setMenu(!header.classList.contains('open')));
  document.addEventListener('keydown',event => {
    if (event.key === 'Escape' && header.classList.contains('open')) {
      setMenu(false);
      menu.focus({preventScroll:true});
    }
  });
  document.addEventListener('click',event => {
    if (!menu.contains(event.target) && header.classList.contains('open')) setMenu(false);
  });
  document.addEventListener('focusin',event => {
    if (!header.contains(event.target) && header.classList.contains('open')) setMenu(false);
  });
  window.addEventListener('resize',() => {
    if (header.classList.contains('open') && !menu.offsetWidth) setMenu(false);
  });

  // Public examples only. This page never sends requests or handles API keys.
  const examples = {gpt:'gpt-5.4', claude:'claude-opus-4-8'};
  let resetCopy;
  document.querySelectorAll('[data-provider]').forEach(control => {
    control.addEventListener('click',() => {
      const provider = control.dataset.provider;
      document.querySelectorAll('.choices button').forEach(el => {
        el.setAttribute('aria-pressed',String(el.dataset.provider===provider));
      });
      $('#model-id').textContent = JSON.stringify(examples[provider]);
      $('pre').scrollLeft = 0;
      clearTimeout(resetCopy);
      copyText.textContent = current.copy;
    });
  });
  $('#copy').addEventListener('click', async () => {
    const example = $('pre code');
    let copied = false;
    try {
      await navigator.clipboard.writeText(example.textContent);
      copied = true;
    } catch {
      const selection = window.getSelection();
      const range = document.createRange();
      range.selectNodeContents(example);
      selection.removeAllRanges();
      selection.addRange(range);
      try { copied = document.execCommand('copy'); } catch { /* Keep selected for manual copy. */ }
      if (copied) selection.removeAllRanges();
    }
    copyText.textContent = copied ? current.copied : current.manual;
    clearTimeout(resetCopy);
    resetCopy = setTimeout(() => { copyText.textContent = current.copy; },2500);
  });
})();
