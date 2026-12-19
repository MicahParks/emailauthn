package oidc

import (
	"strings"

	"github.com/MicahParks/emailauthn/internal/emailtmpl"
)

type text int

const (
	textSignInFailed text = iota
	textSignOutFailed
	textSignedOut
	textCloseWindow
	textHelp
	textContinue
	textContinueNote
	textAccessDenied
	textSignInUnreadable
	textSignInRepeated
	textClientUnknown
	textRedirectMismatch
	textSignOutUnreadable
	textSignOutRepeated
	textHintClientMismatch
	textHintInvalid
	textReturnWithoutClient
	textPostLogoutMismatch
	textCount
)

type texts [textCount]string

func (t texts) fill(key text, name, value string) string {
	return strings.ReplaceAll(t[key], "{"+name+"}", value)
}

func textsFor(locale string) texts {
	if t, ok := localeTexts[locale]; ok {
		return t
	}
	return localeTexts[emailtmpl.DefaultLocale]
}

var localeTexts = map[string]texts{
	"en": {
		textSignInFailed:        "This sign-in link does not work",
		textSignOutFailed:       "This sign-out link does not work",
		textSignedOut:           "You are signed out",
		textCloseWindow:         "You can close this window.",
		textHelp:                "Get help",
		textContinue:            "Continue",
		textContinueNote:        "To go back to the application, select Continue.",
		textAccessDenied:        "Your account may not sign in to {client}. Ask its administrator for access.",
		textSignInUnreadable:    "The sign-in request could not be read.",
		textSignInRepeated:      "{parameter} is repeated in the sign-in request.",
		textClientUnknown:       "The application that sent you here is not registered: its client_id names no OpenID Connect client of this project.",
		textRedirectMismatch:    "The application asked to return you to an address it has not registered. Its redirect_uri must be added to the client exactly as sent.",
		textSignOutUnreadable:   "The sign-out request could not be read.",
		textSignOutRepeated:     "{parameter} is repeated or too long in the sign-out request.",
		textHintClientMismatch:  "The sign-out request names one application in client_id and another in id_token_hint.",
		textHintInvalid:         "The application's id_token_hint is not an ID token this project issued, so its post_logout_redirect_uri cannot be checked. Send the ID token from the sign-in unchanged, or client_id.",
		textReturnWithoutClient: "The application asked to return you to an address but did not say which application it is. Send id_token_hint or client_id with post_logout_redirect_uri.",
		textPostLogoutMismatch:  "The application asked to return you to an address it has not registered for sign-out. Its post_logout_redirect_uri must be added to the client exactly as sent.",
	},
	"de": {
		textSignInFailed:        "Dieser Anmeldelink funktioniert nicht",
		textSignOutFailed:       "Dieser Abmeldelink funktioniert nicht",
		textSignedOut:           "Sie sind abgemeldet",
		textCloseWindow:         "Sie können dieses Fenster schließen.",
		textHelp:                "Hilfe erhalten",
		textContinue:            "Weiter",
		textContinueNote:        "Wählen Sie „Weiter“, um zur Anwendung zurückzukehren.",
		textAccessDenied:        "Mit Ihrem Konto ist keine Anmeldung bei {client} möglich. Bitten Sie den Administrator um Zugriff.",
		textSignInUnreadable:    "Die Anmeldeanfrage konnte nicht gelesen werden.",
		textSignInRepeated:      "{parameter} kommt in der Anmeldeanfrage mehrfach vor.",
		textClientUnknown:       "Die Anwendung, die Sie hierher geleitet hat, ist nicht registriert: Zu ihrer client_id gibt es in diesem Projekt keinen OpenID-Connect-Client.",
		textRedirectMismatch:    "Die Anwendung möchte Sie an eine Adresse zurückleiten, die sie nicht registriert hat. Die redirect_uri muss genau wie gesendet beim Client eingetragen werden.",
		textSignOutUnreadable:   "Die Abmeldeanfrage konnte nicht gelesen werden.",
		textSignOutRepeated:     "{parameter} kommt in der Abmeldeanfrage mehrfach vor oder ist zu lang.",
		textHintClientMismatch:  "Die Abmeldeanfrage nennt in client_id eine Anwendung und in id_token_hint eine andere.",
		textHintInvalid:         "Der id_token_hint der Anwendung ist kein ID-Token, das dieses Projekt ausgestellt hat. Daher kann die post_logout_redirect_uri nicht geprüft werden. Senden Sie das ID-Token der Anmeldung unverändert oder client_id.",
		textReturnWithoutClient: "Die Anwendung möchte Sie an eine Adresse zurückleiten, hat aber nicht angegeben, welche Anwendung sie ist. Senden Sie id_token_hint oder client_id zusammen mit post_logout_redirect_uri.",
		textPostLogoutMismatch:  "Die Anwendung möchte Sie an eine Adresse zurückleiten, die sie nicht für die Abmeldung registriert hat. Die post_logout_redirect_uri muss genau wie gesendet beim Client eingetragen werden.",
	},
	"es": {
		textSignInFailed:        "Este enlace de inicio de sesión no funciona",
		textSignOutFailed:       "Este enlace de cierre de sesión no funciona",
		textSignedOut:           "Ha cerrado sesión",
		textCloseWindow:         "Puede cerrar esta ventana.",
		textHelp:                "Obtener ayuda",
		textContinue:            "Continuar",
		textContinueNote:        "Para volver a la aplicación, seleccione Continuar.",
		textAccessDenied:        "Su cuenta no puede iniciar sesión en {client}. Solicite acceso al administrador.",
		textSignInUnreadable:    "No se ha podido leer la solicitud de inicio de sesión.",
		textSignInRepeated:      "{parameter} está repetido en la solicitud de inicio de sesión.",
		textClientUnknown:       "La aplicación que le ha enviado aquí no está registrada: su client_id no corresponde a ningún cliente de OpenID Connect de este proyecto.",
		textRedirectMismatch:    "La aplicación ha pedido devolverle a una dirección que no ha registrado. Su redirect_uri debe añadirse al cliente exactamente como se ha enviado.",
		textSignOutUnreadable:   "No se ha podido leer la solicitud de cierre de sesión.",
		textSignOutRepeated:     "{parameter} está repetido o es demasiado largo en la solicitud de cierre de sesión.",
		textHintClientMismatch:  "La solicitud de cierre de sesión indica una aplicación en client_id y otra en id_token_hint.",
		textHintInvalid:         "El id_token_hint de la aplicación no es un token de ID emitido por este proyecto, por lo que no se puede comprobar su post_logout_redirect_uri. Envíe sin cambios el token de ID del inicio de sesión, o client_id.",
		textReturnWithoutClient: "La aplicación ha pedido devolverle a una dirección, pero no ha indicado qué aplicación es. Envíe id_token_hint o client_id junto con post_logout_redirect_uri.",
		textPostLogoutMismatch:  "La aplicación ha pedido devolverle a una dirección que no ha registrado para el cierre de sesión. Su post_logout_redirect_uri debe añadirse al cliente exactamente como se ha enviado.",
	},
	"fr": {
		textSignInFailed:        "Ce lien de connexion ne fonctionne pas",
		textSignOutFailed:       "Ce lien de déconnexion ne fonctionne pas",
		textSignedOut:           "Déconnexion réussie",
		textCloseWindow:         "Vous pouvez fermer cette fenêtre.",
		textHelp:                "Obtenir de l'aide",
		textContinue:            "Continuer",
		textContinueNote:        "Pour revenir à l'application, sélectionnez Continuer.",
		textAccessDenied:        "Votre compte ne peut pas se connecter à {client}. Demandez l'accès à son administrateur.",
		textSignInUnreadable:    "La demande de connexion n'a pas pu être lue.",
		textSignInRepeated:      "{parameter} est répété dans la demande de connexion.",
		textClientUnknown:       "L'application à l'origine de cette demande n'est pas enregistrée\u00a0: son client_id ne désigne aucun client OpenID Connect de ce projet.",
		textRedirectMismatch:    "L'application a demandé à vous renvoyer vers une adresse qu'elle n'a pas enregistrée. Son redirect_uri doit être ajouté au client exactement tel qu'il a été envoyé.",
		textSignOutUnreadable:   "La demande de déconnexion n'a pas pu être lue.",
		textSignOutRepeated:     "{parameter} est répété ou trop long dans la demande de déconnexion.",
		textHintClientMismatch:  "La demande de déconnexion désigne une application dans client_id et une autre dans id_token_hint.",
		textHintInvalid:         "L'id_token_hint de l'application n'est pas un jeton d'identité émis par ce projet, son post_logout_redirect_uri ne peut donc pas être vérifié. Envoyez le jeton d'identité de la connexion tel quel, ou client_id.",
		textReturnWithoutClient: "L'application a demandé à vous renvoyer vers une adresse sans dire de quelle application il s'agit. Envoyez id_token_hint ou client_id avec post_logout_redirect_uri.",
		textPostLogoutMismatch:  "L'application a demandé à vous renvoyer vers une adresse qu'elle n'a pas enregistrée pour la déconnexion. Son post_logout_redirect_uri doit être ajouté au client exactement tel qu'il a été envoyé.",
	},
	"it": {
		textSignInFailed:        "Questo link di accesso non funziona",
		textSignOutFailed:       "Questo link di uscita non funziona",
		textSignedOut:           "Uscita effettuata",
		textCloseWindow:         "Puoi chiudere questa finestra.",
		textHelp:                "Chiedi aiuto",
		textContinue:            "Continua",
		textContinueNote:        "Per tornare all'applicazione, seleziona Continua.",
		textAccessDenied:        "Il tuo account non può accedere a {client}. Chiedi l'accesso al suo amministratore.",
		textSignInUnreadable:    "Non è stato possibile leggere la richiesta di accesso.",
		textSignInRepeated:      "{parameter} è ripetuto nella richiesta di accesso.",
		textClientUnknown:       "L'applicazione che ti ha indirizzato qui non è registrata: il suo client_id non corrisponde ad alcun client OpenID Connect di questo progetto.",
		textRedirectMismatch:    "L'applicazione ha chiesto di riportarti a un indirizzo che non ha registrato. Il suo redirect_uri deve essere aggiunto al client esattamente come è stato inviato.",
		textSignOutUnreadable:   "Non è stato possibile leggere la richiesta di uscita.",
		textSignOutRepeated:     "{parameter} è ripetuto o troppo lungo nella richiesta di uscita.",
		textHintClientMismatch:  "La richiesta di uscita indica un'applicazione in client_id e un'altra in id_token_hint.",
		textHintInvalid:         "L'id_token_hint dell'applicazione non è un token ID emesso da questo progetto, quindi il suo post_logout_redirect_uri non può essere verificato. Invia il token ID dell'accesso senza modifiche, oppure client_id.",
		textReturnWithoutClient: "L'applicazione ha chiesto di riportarti a un indirizzo, ma non ha indicato di quale applicazione si tratta. Invia id_token_hint o client_id insieme a post_logout_redirect_uri.",
		textPostLogoutMismatch:  "L'applicazione ha chiesto di riportarti a un indirizzo che non ha registrato per l'uscita. Il suo post_logout_redirect_uri deve essere aggiunto al client esattamente come è stato inviato.",
	},
	"ja": {
		textSignInFailed:        "このログイン用リンクは機能しません",
		textSignOutFailed:       "このログアウト用リンクは機能しません",
		textSignedOut:           "ログアウトしました",
		textCloseWindow:         "このウィンドウは閉じてかまいません。",
		textHelp:                "ヘルプを見る",
		textContinue:            "続行",
		textContinueNote:        "アプリケーションに戻るには、「続行」を選択してください。",
		textAccessDenied:        "お使いのアカウントでは {client} にログインできません。管理者にアクセス権を依頼してください。",
		textSignInUnreadable:    "ログインのリクエストを読み取れませんでした。",
		textSignInRepeated:      "ログインのリクエストで {parameter} が重複しています。",
		textClientUnknown:       "このページに移動させたアプリケーションは登録されていません。その client_id に対応する OpenID Connect クライアントが、このプロジェクトにありません。",
		textRedirectMismatch:    "アプリケーションが、登録されていないアドレスに戻すよう求めました。redirect_uri を、送信されたとおりにクライアントへ追加する必要があります。",
		textSignOutUnreadable:   "ログアウトのリクエストを読み取れませんでした。",
		textSignOutRepeated:     "ログアウトのリクエストで {parameter} が重複しているか、長すぎます。",
		textHintClientMismatch:  "ログアウトのリクエストで、client_id と id_token_hint が別々のアプリケーションを指しています。",
		textHintInvalid:         "アプリケーションの id_token_hint は、このプロジェクトが発行した ID トークンではないため、post_logout_redirect_uri を確認できません。ログイン時の ID トークンをそのまま送信するか、client_id を送信してください。",
		textReturnWithoutClient: "アプリケーションがアドレスに戻すよう求めましたが、どのアプリケーションかを示していません。post_logout_redirect_uri とともに id_token_hint または client_id を送信してください。",
		textPostLogoutMismatch:  "アプリケーションが、ログアウト用に登録されていないアドレスに戻すよう求めました。post_logout_redirect_uri を、送信されたとおりにクライアントへ追加する必要があります。",
	},
	"nl": {
		textSignInFailed:        "Deze inloglink werkt niet",
		textSignOutFailed:       "Deze uitloglink werkt niet",
		textSignedOut:           "U bent uitgelogd",
		textCloseWindow:         "U kunt dit venster sluiten.",
		textHelp:                "Hulp krijgen",
		textContinue:            "Doorgaan",
		textContinueNote:        "Kies Doorgaan om terug te gaan naar de applicatie.",
		textAccessDenied:        "Uw account mag niet inloggen bij {client}. Vraag de beheerder om toegang.",
		textSignInUnreadable:    "Het inlogverzoek kon niet worden gelezen.",
		textSignInRepeated:      "{parameter} komt meer dan één keer voor in het inlogverzoek.",
		textClientUnknown:       "De applicatie die u hierheen stuurde is niet geregistreerd: bij de client_id hoort geen OpenID Connect-client van dit project.",
		textRedirectMismatch:    "De applicatie vroeg om u terug te sturen naar een adres dat niet is geregistreerd. De redirect_uri moet precies zoals verzonden aan de client worden toegevoegd.",
		textSignOutUnreadable:   "Het uitlogverzoek kon niet worden gelezen.",
		textSignOutRepeated:     "{parameter} komt meer dan één keer voor in het uitlogverzoek of is te lang.",
		textHintClientMismatch:  "Het uitlogverzoek noemt in client_id een andere applicatie dan in id_token_hint.",
		textHintInvalid:         "De id_token_hint van de applicatie is geen ID-token dat dit project heeft uitgegeven, dus de post_logout_redirect_uri kan niet worden gecontroleerd. Stuur het ID-token van het inloggen ongewijzigd mee, of client_id.",
		textReturnWithoutClient: "De applicatie vroeg om u terug te sturen naar een adres, maar zei niet welke applicatie het is. Stuur id_token_hint of client_id mee met post_logout_redirect_uri.",
		textPostLogoutMismatch:  "De applicatie vroeg om u terug te sturen naar een adres dat niet voor uitloggen is geregistreerd. De post_logout_redirect_uri moet precies zoals verzonden aan de client worden toegevoegd.",
	},
	"pt-BR": {
		textSignInFailed:        "Este link de login não funciona",
		textSignOutFailed:       "Este link de saída não funciona",
		textSignedOut:           "Você saiu",
		textCloseWindow:         "Você pode fechar esta janela.",
		textHelp:                "Obter ajuda",
		textContinue:            "Continuar",
		textContinueNote:        "Para voltar ao aplicativo, selecione Continuar.",
		textAccessDenied:        "Sua conta não pode entrar em {client}. Peça acesso ao administrador.",
		textSignInUnreadable:    "Não foi possível ler a solicitação de login.",
		textSignInRepeated:      "{parameter} está repetido na solicitação de login.",
		textClientUnknown:       "O aplicativo que enviou você para cá não está registrado: o client_id dele não corresponde a nenhum cliente OpenID Connect deste projeto.",
		textRedirectMismatch:    "O aplicativo pediu para levar você de volta a um endereço que ele não registrou. O redirect_uri precisa ser adicionado ao cliente exatamente como foi enviado.",
		textSignOutUnreadable:   "Não foi possível ler a solicitação de saída.",
		textSignOutRepeated:     "{parameter} está repetido ou é longo demais na solicitação de saída.",
		textHintClientMismatch:  "A solicitação de saída indica um aplicativo em client_id e outro em id_token_hint.",
		textHintInvalid:         "O id_token_hint do aplicativo não é um token de ID emitido por este projeto, então o post_logout_redirect_uri não pode ser verificado. Envie o token de ID do login sem alterações, ou client_id.",
		textReturnWithoutClient: "O aplicativo pediu para levar você de volta a um endereço, mas não informou qual aplicativo ele é. Envie id_token_hint ou client_id junto com post_logout_redirect_uri.",
		textPostLogoutMismatch:  "O aplicativo pediu para levar você de volta a um endereço que ele não registrou para a saída. O post_logout_redirect_uri precisa ser adicionado ao cliente exatamente como foi enviado.",
	},
}
