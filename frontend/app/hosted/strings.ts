import {
  defaultLocale,
  format,
  resolveLocale,
  stringsFor,
  type Strings,
} from "@micahparks/emailauthn-web/core";
import { useMemo, useSyncExternalStore } from "react";

const en = {
  sentences: "{first} {second}",
  closeTab: "You can close this tab.",
  startOver: "Go back to the application and start again.",
  startOverAt: "Go back to {client} and start again.",
  loadFailed: "This page could not load. Check your connection, then try again.",
  missingTitle: "This sign-in does not exist",
  missingText: "The link may be old or incomplete.",
  expiredTitle: "This sign-in expired",
  expiredText: "It was open for too long.",
  unboundTitle: "This sign-in is not open in this browser",
  unboundText:
    "It may be old, or it was started in another browser, and only that one can finish it. To sign in here, go back to the application and start again.",
  accessRefusedTitle: "You cannot sign in to this application",
  backTo: "Back to {client}",
  restartTitle: "Start again from the application",
  restartText:
    "This sign-in is already under way for one address. To use another, go back to {client} and start again.",
  failedTitle: "Sign-in could not finish",
  returnNote: "You go back to {origin} when you are signed in.",
  stepUpNote: "{client} asks you to confirm it's you before you go on.",
  refusedTitle: "Sign-in cannot continue",
  refusedText:
    "The address {client} gave for returning to it is not valid. Tell the people who run it.",
  leaving: "Taking you back to {client}…",
  stalled: "Nothing happening?",
  continueTo: "Continue to {client}",
  usedStartOver: "If you are not signed in yet, go back to the application and start again.",
  elsewhereText:
    "This link finishes in the browser that asked for it. Open it there, or enter the code from the email.",
  linkFailedText:
    "Check your connection and open the link again, or go back to the application and start again.",
  signOutOf: "Sign out of {product}",
  signOutAsk: "Sign out?",
  signOutOfAsk: "Sign out of {client}?",
  signedInHere: "You are signed in here in this browser.",
  signedInTo: "You are signed in to {product} in this browser.",
  logoutAsked: "{client} asks to sign you out.",
  logoutEffect: "Signing out ends that sign-in for every application that uses it.",
  actionFailed: "That did not work. Check your connection, then try again.",
  staySignedIn: "Stay signed in",
  signedOutTitle: "You're signed out",
  stillSignedInTitle: "You're still signed in",
  logoutUnboundTitle: "This sign-out is not open in this browser",
  logoutUnboundText: "The link may be old or incomplete, or it was started in another browser.",
  logoutStartOver: "To sign out, go back to the application and sign out there again.",
  logoutAnsweredTitle: "This sign-out was already answered",
  logoutExpiredTitle: "This sign-out expired",
  confirmSessionAsk: "Continue to {client} as {address}?",
  confirmSessionText: "Continue only if you are signing in to {client} now.",
  useAnotherAccount: "Use another account",
};

type PageStrings = Record<keyof typeof en, string>;

const de: PageStrings = {
  sentences: "{first} {second}",
  closeTab: "Sie können diesen Tab schließen.",
  startOver: "Kehren Sie zur Anwendung zurück und beginnen Sie erneut.",
  startOverAt: "Kehren Sie zu {client} zurück und beginnen Sie erneut.",
  loadFailed:
    "Diese Seite konnte nicht geladen werden. Prüfen Sie Ihre Verbindung und versuchen Sie es erneut.",
  missingTitle: "Diese Anmeldung gibt es nicht",
  missingText: "Der Link ist möglicherweise veraltet oder unvollständig.",
  expiredTitle: "Diese Anmeldung ist abgelaufen",
  expiredText: "Sie war zu lange geöffnet.",
  unboundTitle: "Diese Anmeldung ist in diesem Browser nicht geöffnet",
  unboundText:
    "Sie ist möglicherweise veraltet oder wurde in einem anderen Browser begonnen, und nur dieser kann sie abschließen. Um sich hier anzumelden, kehren Sie zur Anwendung zurück und beginnen Sie erneut.",
  accessRefusedTitle: "Sie können sich bei dieser Anwendung nicht anmelden",
  backTo: "Zurück zu {client}",
  restartTitle: "Beginnen Sie in der Anwendung erneut",
  restartText:
    "Diese Anmeldung läuft bereits für eine Adresse. Um eine andere zu verwenden, kehren Sie zu {client} zurück und beginnen Sie erneut.",
  failedTitle: "Die Anmeldung konnte nicht abgeschlossen werden",
  returnNote: "Nach der Anmeldung kehren Sie zu {origin} zurück.",
  stepUpNote: "{client} bittet Sie, Ihre Identität zu bestätigen, bevor Sie fortfahren.",
  refusedTitle: "Die Anmeldung kann nicht fortgesetzt werden",
  refusedText:
    "Die Adresse, die {client} für die Rückkehr angegeben hat, ist ungültig. Informieren Sie die Betreiber.",
  leaving: "Sie werden zu {client} zurückgeleitet…",
  stalled: "Es passiert nichts?",
  continueTo: "Weiter zu {client}",
  usedStartOver:
    "Wenn Sie noch nicht angemeldet sind, kehren Sie zur Anwendung zurück und beginnen Sie erneut.",
  elsewhereText:
    "Dieser Link funktioniert nur in dem Browser, der ihn angefordert hat. Öffnen Sie ihn dort oder geben Sie den Code aus der E-Mail ein.",
  linkFailedText:
    "Prüfen Sie Ihre Verbindung und öffnen Sie den Link erneut, oder kehren Sie zur Anwendung zurück und beginnen Sie erneut.",
  signOutOf: "Von {product} abmelden",
  signOutAsk: "Abmelden?",
  signOutOfAsk: "Von {client} abmelden?",
  signedInHere: "Sie sind hier in diesem Browser angemeldet.",
  signedInTo: "Sie sind in diesem Browser bei {product} angemeldet.",
  logoutAsked: "{client} möchte Sie abmelden.",
  logoutEffect: "Die Abmeldung beendet diese Anmeldung für alle Anwendungen, die sie nutzen.",
  actionFailed:
    "Das hat nicht funktioniert. Prüfen Sie Ihre Verbindung und versuchen Sie es erneut.",
  staySignedIn: "Angemeldet bleiben",
  signedOutTitle: "Sie sind abgemeldet",
  stillSignedInTitle: "Sie sind weiterhin angemeldet",
  logoutUnboundTitle: "Diese Abmeldung ist in diesem Browser nicht geöffnet",
  logoutUnboundText:
    "Der Link ist möglicherweise veraltet oder unvollständig, oder die Abmeldung wurde in einem anderen Browser begonnen.",
  logoutStartOver:
    "Um sich abzumelden, kehren Sie zur Anwendung zurück und melden Sie sich dort erneut ab.",
  logoutAnsweredTitle: "Diese Abmeldung wurde bereits beantwortet",
  logoutExpiredTitle: "Diese Abmeldung ist abgelaufen",
  confirmSessionAsk: "Als {address} weiter zu {client}?",
  confirmSessionText: "Fahren Sie nur fort, wenn Sie sich gerade bei {client} anmelden.",
  useAnotherAccount: "Anderes Konto verwenden",
};

const es: PageStrings = {
  sentences: "{first} {second}",
  closeTab: "Puede cerrar esta pestaña.",
  startOver: "Vuelva a la aplicación y empiece de nuevo.",
  startOverAt: "Vuelva a {client} y empiece de nuevo.",
  loadFailed: "No se ha podido cargar esta página. Compruebe su conexión e inténtelo de nuevo.",
  missingTitle: "Este inicio de sesión no existe",
  missingText: "Puede que el enlace sea antiguo o esté incompleto.",
  expiredTitle: "Este inicio de sesión ha caducado",
  expiredText: "Ha estado abierto demasiado tiempo.",
  unboundTitle: "Este inicio de sesión no está abierto en este navegador",
  unboundText:
    "Puede que sea antiguo o que se haya iniciado en otro navegador, y solo ese puede completarlo. Para iniciar sesión aquí, vuelva a la aplicación y empiece de nuevo.",
  accessRefusedTitle: "No puede iniciar sesión en esta aplicación",
  backTo: "Volver a {client}",
  restartTitle: "Empiece de nuevo desde la aplicación",
  restartText:
    "Este inicio de sesión ya está en curso para una dirección. Para usar otra, vuelva a {client} y empiece de nuevo.",
  failedTitle: "No se ha podido completar el inicio de sesión",
  returnNote: "Volverá a {origin} cuando haya iniciado sesión.",
  stepUpNote: "{client} le pide que confirme que es usted antes de continuar.",
  refusedTitle: "El inicio de sesión no puede continuar",
  refusedText:
    "La dirección que {client} ha indicado para volver no es válida. Avise a sus responsables.",
  leaving: "Volviendo a {client}…",
  stalled: "¿No ocurre nada?",
  continueTo: "Continuar a {client}",
  usedStartOver: "Si aún no ha iniciado sesión, vuelva a la aplicación y empiece de nuevo.",
  elsewhereText:
    "Este enlace se completa en el navegador que lo solicitó. Ábralo allí o introduzca el código del correo.",
  linkFailedText:
    "Compruebe su conexión y abra el enlace de nuevo, o vuelva a la aplicación y empiece de nuevo.",
  signOutOf: "Cerrar sesión en {product}",
  signOutAsk: "¿Cerrar sesión?",
  signOutOfAsk: "¿Cerrar sesión en {client}?",
  signedInHere: "Ha iniciado sesión aquí, en este navegador.",
  signedInTo: "Ha iniciado sesión en {product} en este navegador.",
  logoutAsked: "{client} pide cerrar su sesión.",
  logoutEffect:
    "Al cerrar sesión, ese inicio de sesión termina para todas las aplicaciones que lo usan.",
  actionFailed: "No se ha podido completar. Compruebe su conexión e inténtelo de nuevo.",
  staySignedIn: "Mantener la sesión iniciada",
  signedOutTitle: "Ha cerrado sesión",
  stillSignedInTitle: "Su sesión sigue iniciada",
  logoutUnboundTitle: "Este cierre de sesión no está abierto en este navegador",
  logoutUnboundText:
    "Puede que el enlace sea antiguo o esté incompleto, o que se haya iniciado en otro navegador.",
  logoutStartOver: "Para cerrar sesión, vuelva a la aplicación y cierre sesión allí de nuevo.",
  logoutAnsweredTitle: "Este cierre de sesión ya se ha respondido",
  logoutExpiredTitle: "Este cierre de sesión ha caducado",
  confirmSessionAsk: "¿Continuar a {client} como {address}?",
  confirmSessionText: "Continúe solo si está iniciando sesión en {client} ahora.",
  useAnotherAccount: "Usar otra cuenta",
};

const fr: PageStrings = {
  sentences: "{first} {second}",
  closeTab: "Vous pouvez fermer cet onglet.",
  startOver: "Retournez dans l'application et recommencez.",
  startOverAt: "Retournez sur {client} et recommencez.",
  loadFailed: "Cette page n'a pas pu se charger. Vérifiez votre connexion, puis réessayez.",
  missingTitle: "Cette connexion n'existe pas",
  missingText: "Le lien est peut-être ancien ou incomplet.",
  expiredTitle: "Cette connexion a expiré",
  expiredText: "Elle est restée ouverte trop longtemps.",
  unboundTitle: "Cette connexion n'est pas ouverte dans ce navigateur",
  unboundText:
    "Elle est peut-être ancienne, ou elle a été commencée dans un autre navigateur, le seul à pouvoir la terminer. Pour vous connecter ici, retournez dans l'application et recommencez.",
  accessRefusedTitle: "Vous ne pouvez pas vous connecter à cette application",
  backTo: "Retour à {client}",
  restartTitle: "Recommencez depuis l'application",
  restartText:
    "Cette connexion est déjà en cours pour une adresse. Pour en utiliser une autre, retournez sur {client} et recommencez.",
  failedTitle: "La connexion n'a pas pu aboutir",
  returnNote: "Vous reviendrez sur {origin} une fois la connexion établie.",
  stepUpNote: "{client} vous demande de confirmer votre identité avant de continuer.",
  refusedTitle: "La connexion ne peut pas se poursuivre",
  refusedText:
    "L'adresse de retour indiquée par {client} n'est pas valide. Prévenez ses responsables.",
  leaving: "Retour vers {client}…",
  stalled: "Rien ne se passe ?",
  continueTo: "Continuer vers {client}",
  usedStartOver:
    "Si la connexion n'est pas encore établie, retournez dans l'application et recommencez.",
  elsewhereText:
    "Ce lien se termine dans le navigateur qui l'a demandé. Ouvrez-le là-bas, ou saisissez le code reçu par e-mail.",
  linkFailedText:
    "Vérifiez votre connexion et ouvrez à nouveau le lien, ou retournez dans l'application et recommencez.",
  signOutOf: "Se déconnecter de {product}",
  signOutAsk: "Se déconnecter ?",
  signOutOfAsk: "Se déconnecter de {client} ?",
  signedInHere: "Une session est ouverte dans ce navigateur.",
  signedInTo: "Une session {product} est ouverte dans ce navigateur.",
  logoutAsked: "{client} demande à vous déconnecter.",
  logoutEffect:
    "La déconnexion met fin à cette session pour toutes les applications qui l'utilisent.",
  actionFailed: "Cela n'a pas fonctionné. Vérifiez votre connexion, puis réessayez.",
  staySignedIn: "Garder la session ouverte",
  signedOutTitle: "Déconnexion réussie",
  stillSignedInTitle: "Votre session reste ouverte",
  logoutUnboundTitle: "Cette déconnexion n'est pas ouverte dans ce navigateur",
  logoutUnboundText:
    "Le lien est peut-être ancien ou incomplet, ou la déconnexion a été commencée dans un autre navigateur.",
  logoutStartOver:
    "Pour vous déconnecter, retournez dans l'application et demandez à nouveau la déconnexion.",
  logoutAnsweredTitle: "Cette déconnexion a déjà reçu une réponse",
  logoutExpiredTitle: "Cette déconnexion a expiré",
  confirmSessionAsk: "Continuer vers {client} en tant que {address} ?",
  confirmSessionText: "Ne continuez que si vous êtes en train de vous connecter à {client}.",
  useAnotherAccount: "Utiliser un autre compte",
};

const it: PageStrings = {
  sentences: "{first} {second}",
  closeTab: "Puoi chiudere questa scheda.",
  startOver: "Torna all'applicazione e ricomincia.",
  startOverAt: "Torna a {client} e ricomincia.",
  loadFailed: "Impossibile caricare questa pagina. Controlla la connessione e riprova.",
  missingTitle: "Questo accesso non esiste",
  missingText: "Il link potrebbe essere vecchio o incompleto.",
  expiredTitle: "Questo accesso è scaduto",
  expiredText: "La pagina è rimasta aperta troppo a lungo.",
  unboundTitle: "Questo accesso non è aperto in questo browser",
  unboundText:
    "Potrebbe essere vecchio, oppure è stato avviato in un altro browser, l'unico che può completarlo. Per accedere qui, torna all'applicazione e ricomincia.",
  accessRefusedTitle: "Non puoi accedere a questa applicazione",
  backTo: "Torna a {client}",
  restartTitle: "Ricomincia dall'applicazione",
  restartText:
    "Questo accesso è già in corso per un indirizzo. Per usarne un altro, torna a {client} e ricomincia.",
  failedTitle: "Impossibile completare l'accesso",
  returnNote: "Tornerai a {origin} una volta effettuato l'accesso.",
  stepUpNote: "{client} ti chiede di confermare la tua identità prima di continuare.",
  refusedTitle: "L'accesso non può continuare",
  refusedText:
    "L'indirizzo indicato da {client} per il ritorno non è valido. Segnalalo ai responsabili.",
  leaving: "Ritorno a {client} in corso…",
  stalled: "Non succede nulla?",
  continueTo: "Continua su {client}",
  usedStartOver: "Se non hai ancora effettuato l'accesso, torna all'applicazione e ricomincia.",
  elsewhereText:
    "Questo link si completa nel browser che lo ha richiesto. Aprilo lì oppure inserisci il codice ricevuto via email.",
  linkFailedText:
    "Controlla la connessione e apri di nuovo il link, oppure torna all'applicazione e ricomincia.",
  signOutOf: "Esci da {product}",
  signOutAsk: "Vuoi uscire?",
  signOutOfAsk: "Vuoi uscire da {client}?",
  signedInHere: "Hai effettuato l'accesso qui, in questo browser.",
  signedInTo: "Hai effettuato l'accesso a {product} in questo browser.",
  logoutAsked: "{client} chiede di farti uscire.",
  logoutEffect: "Uscendo, questo accesso termina per tutte le applicazioni che lo usano.",
  actionFailed: "Operazione non riuscita. Controlla la connessione e riprova.",
  staySignedIn: "Mantieni l'accesso",
  signedOutTitle: "Uscita effettuata",
  stillSignedInTitle: "L'accesso è ancora attivo",
  logoutUnboundTitle: "Questa uscita non è aperta in questo browser",
  logoutUnboundText:
    "Il link potrebbe essere vecchio o incompleto, oppure l'uscita è stata avviata in un altro browser.",
  logoutStartOver: "Per uscire, torna all'applicazione ed esci di nuovo da lì.",
  logoutAnsweredTitle: "Questa uscita ha già ricevuto una risposta",
  logoutExpiredTitle: "Questa uscita è scaduta",
  confirmSessionAsk: "Vuoi continuare su {client} come {address}?",
  confirmSessionText: "Continua solo se stai accedendo a {client} in questo momento.",
  useAnotherAccount: "Usa un altro account",
};

const ja: PageStrings = {
  sentences: "{first}{second}",
  closeTab: "このタブは閉じてかまいません。",
  startOver: "アプリケーションに戻って、最初からやり直してください。",
  startOverAt: "{client} に戻って、最初からやり直してください。",
  loadFailed: "このページを読み込めませんでした。接続を確認して、もう一度お試しください。",
  missingTitle: "このログインは存在しません",
  missingText: "リンクが古いか、不完全な可能性があります。",
  expiredTitle: "このログインは有効期限が切れています",
  expiredText: "開いたまま時間が経ちすぎました。",
  unboundTitle: "このログインはこのブラウザで開かれていません",
  unboundText:
    "古いログインか、別のブラウザで開始された可能性があります。完了できるのは開始したブラウザだけです。ここでログインするには、アプリケーションに戻って、最初からやり直してください。",
  accessRefusedTitle: "このアプリケーションにはログインできません",
  backTo: "{client} に戻る",
  restartTitle: "アプリケーションからやり直してください",
  restartText:
    "このログインは、すでに1つのアドレスで進行中です。別のアドレスを使用するには、{client} に戻って、最初からやり直してください。",
  failedTitle: "ログインを完了できませんでした",
  returnNote: "ログインすると {origin} に戻ります。",
  stepUpNote: "{client} が、続行する前に本人確認を求めています。",
  refusedTitle: "ログインを続行できません",
  refusedText: "{client} が指定した戻り先のアドレスが無効です。運営者にお知らせください。",
  leaving: "{client} に戻っています…",
  stalled: "何も起こりませんか？",
  continueTo: "{client} に進む",
  usedStartOver:
    "まだログインしていない場合は、アプリケーションに戻って、最初からやり直してください。",
  elsewhereText:
    "このリンクは、リクエストしたブラウザでのみ完了できます。そのブラウザで開くか、メールに記載のコードを入力してください。",
  linkFailedText:
    "接続を確認してリンクをもう一度開くか、アプリケーションに戻って、最初からやり直してください。",
  signOutOf: "{product} からログアウト",
  signOutAsk: "ログアウトしますか？",
  signOutOfAsk: "{client} からログアウトしますか？",
  signedInHere: "このブラウザでログインしています。",
  signedInTo: "このブラウザで {product} にログインしています。",
  logoutAsked: "{client} がログアウトを求めています。",
  logoutEffect:
    "ログアウトすると、このログインを使用しているすべてのアプリケーションでログインが終了します。",
  actionFailed: "処理できませんでした。接続を確認して、もう一度お試しください。",
  staySignedIn: "ログインしたままにする",
  signedOutTitle: "ログアウトしました",
  stillSignedInTitle: "ログインしたままです",
  logoutUnboundTitle: "このログアウトはこのブラウザで開かれていません",
  logoutUnboundText:
    "リンクが古いか不完全な可能性、または別のブラウザで開始された可能性があります。",
  logoutStartOver: "ログアウトするには、アプリケーションに戻って、もう一度ログアウトしてください。",
  logoutAnsweredTitle: "このログアウトにはすでに回答済みです",
  logoutExpiredTitle: "このログアウトは有効期限が切れています",
  confirmSessionAsk: "{address} として {client} に進みますか？",
  confirmSessionText: "今 {client} にログインしようとしている場合にのみ続行してください。",
  useAnotherAccount: "別のアカウントを使用",
};

const nl: PageStrings = {
  sentences: "{first} {second}",
  closeTab: "U kunt dit tabblad sluiten.",
  startOver: "Ga terug naar de applicatie en begin opnieuw.",
  startOverAt: "Ga terug naar {client} en begin opnieuw.",
  loadFailed:
    "Deze pagina kon niet worden geladen. Controleer uw verbinding en probeer het opnieuw.",
  missingTitle: "Deze inlogpoging bestaat niet",
  missingText: "De link is mogelijk oud of onvolledig.",
  expiredTitle: "Deze inlogpoging is verlopen",
  expiredText: "De pagina stond te lang open.",
  unboundTitle: "Deze inlogpoging is niet geopend in deze browser",
  unboundText:
    "De inlogpoging is mogelijk oud, of is in een andere browser gestart, en alleen die browser kan haar afronden. Om hier in te loggen gaat u terug naar de applicatie en begint u opnieuw.",
  accessRefusedTitle: "U kunt niet inloggen bij deze applicatie",
  backTo: "Terug naar {client}",
  restartTitle: "Begin opnieuw vanuit de applicatie",
  restartText:
    "Deze inlogpoging loopt al voor één adres. Om een ander adres te gebruiken gaat u terug naar {client} en begint u opnieuw.",
  failedTitle: "Het inloggen kon niet worden voltooid",
  returnNote: "U gaat terug naar {origin} zodra u bent ingelogd.",
  stepUpNote: "{client} vraagt u te bevestigen dat u het bent voordat u verdergaat.",
  refusedTitle: "Inloggen kan niet verdergaan",
  refusedText:
    "Het adres dat {client} opgaf om naar terug te keren is niet geldig. Meld dit aan de beheerders.",
  leaving: "U gaat terug naar {client}…",
  stalled: "Gebeurt er niets?",
  continueTo: "Doorgaan naar {client}",
  usedStartOver: "Bent u nog niet ingelogd? Ga dan terug naar de applicatie en begin opnieuw.",
  elsewhereText:
    "Deze link werkt alleen in de browser die erom vroeg. Open hem daar, of voer de code uit de e-mail in.",
  linkFailedText:
    "Controleer uw verbinding en open de link opnieuw, of ga terug naar de applicatie en begin opnieuw.",
  signOutOf: "Uitloggen bij {product}",
  signOutAsk: "Uitloggen?",
  signOutOfAsk: "Uitloggen bij {client}?",
  signedInHere: "U bent hier in deze browser ingelogd.",
  signedInTo: "U bent in deze browser ingelogd bij {product}.",
  logoutAsked: "{client} vraagt om u uit te loggen.",
  logoutEffect:
    "Als u uitlogt, eindigt deze inlogsessie voor elke applicatie die er gebruik van maakt.",
  actionFailed: "Dat is niet gelukt. Controleer uw verbinding en probeer het opnieuw.",
  staySignedIn: "Ingelogd blijven",
  signedOutTitle: "U bent uitgelogd",
  stillSignedInTitle: "U bent nog ingelogd",
  logoutUnboundTitle: "Dit uitlogverzoek is niet geopend in deze browser",
  logoutUnboundText:
    "De link is mogelijk oud of onvolledig, of het uitloggen is in een andere browser gestart.",
  logoutStartOver: "Om uit te loggen gaat u terug naar de applicatie en logt u daar opnieuw uit.",
  logoutAnsweredTitle: "Dit uitlogverzoek is al beantwoord",
  logoutExpiredTitle: "Dit uitlogverzoek is verlopen",
  confirmSessionAsk: "Doorgaan naar {client} als {address}?",
  confirmSessionText: "Ga alleen door als u nu bij {client} inlogt.",
  useAnotherAccount: "Ander account gebruiken",
};

const ptBR: PageStrings = {
  sentences: "{first} {second}",
  closeTab: "Você pode fechar esta aba.",
  startOver: "Volte ao aplicativo e comece de novo.",
  startOverAt: "Volte para {client} e comece de novo.",
  loadFailed: "Não foi possível carregar esta página. Verifique sua conexão e tente novamente.",
  missingTitle: "Este login não existe",
  missingText: "O link pode ser antigo ou estar incompleto.",
  expiredTitle: "Este login expirou",
  expiredText: "A página ficou aberta por tempo demais.",
  unboundTitle: "Este login não está aberto neste navegador",
  unboundText:
    "Ele pode ser antigo ou ter sido iniciado em outro navegador, e só aquele navegador pode concluí-lo. Para entrar aqui, volte ao aplicativo e comece de novo.",
  accessRefusedTitle: "Você não pode entrar neste aplicativo",
  backTo: "Voltar para {client}",
  restartTitle: "Comece de novo pelo aplicativo",
  restartText:
    "Este login já está em andamento para um endereço. Para usar outro, volte para {client} e comece de novo.",
  failedTitle: "Não foi possível concluir o login",
  returnNote: "Você voltará para {origin} depois de entrar.",
  stepUpNote: "{client} pede que você confirme que é você antes de continuar.",
  refusedTitle: "O login não pode continuar",
  refusedText:
    "O endereço que {client} informou para o retorno não é válido. Avise os responsáveis.",
  leaving: "Voltando para {client}…",
  stalled: "Nada acontece?",
  continueTo: "Continuar para {client}",
  usedStartOver: "Se você ainda não entrou, volte ao aplicativo e comece de novo.",
  elsewhereText:
    "Este link é concluído no navegador que o pediu. Abra-o lá ou digite o código do e-mail.",
  linkFailedText:
    "Verifique sua conexão e abra o link novamente, ou volte ao aplicativo e comece de novo.",
  signOutOf: "Sair de {product}",
  signOutAsk: "Sair?",
  signOutOfAsk: "Sair de {client}?",
  signedInHere: "Você está conectado aqui, neste navegador.",
  signedInTo: "Você está conectado a {product} neste navegador.",
  logoutAsked: "{client} pede para desconectar você.",
  logoutEffect: "Ao sair, esse login termina para todos os aplicativos que o usam.",
  actionFailed: "Não foi possível concluir. Verifique sua conexão e tente novamente.",
  staySignedIn: "Continuar conectado",
  signedOutTitle: "Você saiu",
  stillSignedInTitle: "Você continua conectado",
  logoutUnboundTitle: "Esta saída não está aberta neste navegador",
  logoutUnboundText:
    "O link pode ser antigo ou estar incompleto, ou a saída foi iniciada em outro navegador.",
  logoutStartOver: "Para sair, volte ao aplicativo e saia de novo por lá.",
  logoutAnsweredTitle: "Esta saída já foi respondida",
  logoutExpiredTitle: "Esta saída expirou",
  confirmSessionAsk: "Continuar para {client} como {address}?",
  confirmSessionText: "Continue somente se você estiver entrando em {client} agora.",
  useAnotherAccount: "Usar outra conta",
};

export const pageStrings: Readonly<Record<string, PageStrings>> = {
  de,
  en,
  es,
  fr,
  it,
  ja,
  nl,
  "pt-BR": ptBR,
};

export type HostedStrings = Strings & PageStrings;

export interface HostedText {
  locale: string;
  strings: HostedStrings;
}

export function hostedText(tag: string): HostedText {
  const locale = resolveLocale(tag);
  return { locale, strings: { ...stringsFor(locale), ...(pageStrings[locale] ?? en) } };
}

export function sentences(strings: HostedStrings, ...all: string[]): string {
  return all.reduce((first, second) => format(strings.sentences, { first, second }));
}

export function signedInText(strings: HostedStrings, product: string): string {
  return product === "" ? strings.signedInHere : format(strings.signedInTo, { product });
}

export function browserLocale(languages: readonly string[]): string {
  for (const tag of languages) {
    const locale = resolveLocale(tag);
    if (locale !== defaultLocale || tag.toLowerCase().split(/[-_]/)[0] === defaultLocale) {
      return locale;
    }
  }
  return defaultLocale;
}

function watchLanguages(changed: () => void): () => void {
  window.addEventListener("languagechange", changed);
  return () => window.removeEventListener("languagechange", changed);
}

export function useHostedText(known?: string): HostedText {
  const browser = useSyncExternalStore(
    watchLanguages,
    () => browserLocale(navigator.languages),
    () => defaultLocale,
  );
  const tag = known || browser;
  return useMemo(() => hostedText(tag), [tag]);
}
