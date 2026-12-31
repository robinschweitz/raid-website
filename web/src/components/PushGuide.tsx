import type { ReactNode } from 'react'
import { Link } from '../router'

// The guide chapter on push notifications (FR-28.6, FR-32). Phone screenshots come
// from the docs tour like the other guide images; screens of the phone or PC itself
// are drawn, because the site cannot take them.

function PhoneShot({ name, caption }: { name: string, caption: string }) {
  const src = `/anleitung/${name}.webp`
  return <a className="push-guide-screen" href={src} target="_blank" rel="noreferrer" title="Bild in voller Größe öffnen">
    <img src={src} alt={caption} loading="lazy" width={780} height={840} />
  </a>
}

function Step({ title, children, picture }: { title: string, children: ReactNode, picture: ReactNode }) {
  return <li>
    <div><strong>{title}</strong><p>{children}</p></div>
    {picture}
  </li>
}

function Notice({ text }: { text: string }) {
  return <div className="push-guide-notice">
    <img src="/app-icon-192.png" alt="" width={40} height={40} />
    <span><strong>RAID</strong>{text}</span>
  </div>
}

// The texts are the fixed ones of public/sw.js (FR-32.5).
const notices = [
  { text: 'Es wurde ein neuer Raid geplant.', hint: 'Zum Anmelden oder Absagen.' },
  { text: 'Du stehst in einer Raid-Aufstellung.', hint: 'Das Raidteam hat dich eingeplant.' },
  { text: 'Es gibt eine neue Umfrage.', hint: 'Zum Abstimmen.' },
  { text: 'Du wirst als Ersatz angefragt.', hint: 'Du hast 15 Minuten: antippen, dann „Annehmen“ oder „Ablehnen“.' },
]

function jumpTo(id: string) {
  document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

export function PushGuide() {
  return <div className="push-guide">
    <p>Die Website meldet sich auf deinem Gerät, wenn es etwas Neues gibt, auch wenn du sie gerade nicht offen hast. Das ist freiwillig, und du schaltest es einmal pro Gerät ein. Du brauchst <strong>keine App aus dem Store, keine Telefonnummer und keine E-Mail-Adresse</strong>.</p>
    <div className="push-guide-jump" role="group" aria-label="Gerät wählen">
      <button type="button" onClick={() => jumpTo('nachrichten-einschalten')}>Ich habe Android</button>
      <button type="button" onClick={() => jumpTo('nachrichten-iphone')}>Ich habe ein iPhone</button>
      <button type="button" onClick={() => jumpTo('nachrichten-pc')}>Ich sitze am PC</button>
    </div>

    <h3>Diese Nachrichten gibt es</h3>
    <p>Es steht absichtlich nur ein kurzer Satz drin, ohne Namen und Termine. Tippst du darauf, öffnet sich die Website mit den Details.</p>
    <ul className="push-guide-notices">
      {notices.map((notice) => <li key={notice.text}><Notice text={notice.text} /><span className="muted">{notice.hint}</span></li>)}
    </ul>

    <h3 id="nachrichten-iphone">iPhone und iPad: zuerst auf den Home-Bildschirm</h3>
    <p>Apple erlaubt Nachrichten einer Website nur, wenn sie als Symbol auf dem Home-Bildschirm liegt. Du brauchst iOS 16.4 oder neuer. Mit Android überspringst du diesen Teil.</p>
    <ol className="push-guide-steps">
      <Step title="In Safari öffnen" picture={<PhoneShot name="24-handy-iphone-hinweis" caption="Website am iPhone, der Hinweis „RAID vom Startbildschirm öffnen“ ist markiert" />}>Oben steht auch schon der Hinweis dazu.</Step>
      <Step title="„Teilen“, dann „Zum Home-Bildschirm“" picture={<div className="push-guide-screen push-guide-share" role="img" aria-label="Nachgezeichnetes Teilen-Menü, „Zum Home-Bildschirm“ ist markiert"><span>Kopieren</span><span>Zur Leseliste</span><span className="marked">Zum Home-Bildschirm</span><span>Auf Seite suchen</span></div>}>„Teilen“ ist das Quadrat mit dem Pfeil nach oben. Bei neueren iPhones liegt es manchmal hinter den drei Punkten.</Step>
      <Step title="Ab jetzt das RAID-Symbol nehmen" picture={<div className="push-guide-screen push-guide-home" role="img" aria-label="Nachgezeichneter Home-Bildschirm mit dem RAID-Symbol"><i /><i /><i /><i /><span><img src="/app-icon-192.png" alt="" />RAID</span><i /><i /><i /><i /></div>}>Öffne die Seite über das neue Symbol und logge dich dort einmal ein. In Safari selbst lassen sich die Nachrichten nicht einschalten.</Step>
    </ol>

    <h3 id="nachrichten-einschalten">Einschalten: drei Schritte</h3>
    <p>Auf Android geht das direkt im Browser, am besten in Chrome. Auf dem iPhone machst du hier im RAID-Symbol weiter. Eingeloggt musst du in beiden Fällen sein.</p>
    <ol className="push-guide-steps">
      <Step title="Oben auf deinen Namen tippen" picture={<PhoneShot name="25-handy-name" caption="Übersicht am Handy, der eigene Name ist markiert" />}>Er steht in der Nähe von „Abmelden“.</Step>
      <Step title="„Konto“ antippen" picture={<PhoneShot name="26-handy-konto" caption="Eigenes Profil am Handy, der Reiter Konto ist markiert" />}>Das ist der letzte Reiter in deinem Profil.</Step>
      <Step title="„Benachrichtigungen aktivieren“" picture={<PhoneShot name="27-handy-benachrichtigungen" caption="Bereich Benachrichtigungen am Handy, der Knopf „Benachrichtigungen aktivieren“ ist markiert" />}>Etwas nach unten scrollen, antippen und die Frage des Handys mit „Erlauben“ bestätigen.</Step>
    </ol>
    <p className="guide-tip"><strong>Geschafft, wenn dort „Auf diesem Gerät: aktiv“ steht.</strong> Abschalten geht an derselben Stelle. Die Nachrichten bleiben an, auch wenn du dich später neu anmeldest. Sie enden auf diesem Gerät, wenn du dich abmeldest oder sich jemand anderes dort anmeldet, und nach einer Passwortänderung auf deinen anderen Geräten.</p>

    <h3 id="nachrichten-pc">Am PC</h3>
    <div className="push-guide-pc-row">
      <div>
        <p>Am PC sind es dieselben drei Schritte, in Chrome, Edge oder Firefox. Installieren musst du nichts. Die Meldung erscheint am Bildschirmrand, bei Windows unten rechts, beim Mac oben rechts.</p>
        <ul>
          <li><strong>Der Browser muss laufen.</strong> Die Website darfst du schließen. Ist der ganze Browser zu, kommt meist nichts.</li>
          <li><strong>Beim Zocken aufpassen.</strong> Bei Spielen im Vollbild zeigt Windows Meldungen oft nicht an. Für Ersatzanfragen ist das Handy besser.</li>
          <li><strong>Meldung verpasst?</strong> Klick bei Windows unten rechts auf die Uhr. Dort liegen die letzten Meldungen meistens noch.</li>
        </ul>
      </div>
      <div className="push-guide-pc" role="img" aria-label="Nachgezeichneter Windows-Bildschirm, unten rechts steht die Meldung: RAID, Es wurde ein neuer Raid geplant."><Notice text="Es wurde ein neuer Raid geplant." /></div>
    </div>

    <h3>Was ist das eigentlich?</h3>
    <dl className="guide-faq">
      <dt>Ist das eine App?</dt>
      <dd>Nein. Das RAID-Symbol öffnet nur die Website, ohne Adresszeile. Es gibt nichts im App Store und keine Updates, um die du dich kümmern musst.</dd>
      <dt>Braucht ihr meine Nummer?</dt>
      <dd>Nein. Das ist keine SMS und kein WhatsApp. Beim Einschalten legt dein Browser eine Art Briefkasten für genau dieses Gerät an, und nur dorthin schickt die Website etwas.</dd>
      <dt>Wer kann mitlesen?</dt>
      <dd>Zugestellt wird über den Hersteller deines Browsers, also Google, Apple, Mozilla oder Microsoft. Er sieht, dass etwas kommt, aber nicht den Inhalt. Mehr dazu steht unter <Link to="/datenschutz">Datenschutz</Link>.</dd>
    </dl>

    <h3>Es kommt nichts an?</h3>
    <dl className="guide-faq">
      <dt>Steht im Konto „aktiv“?</dt>
      <dd>Wenn nicht, schalte es dort wieder ein. Nach dem Abmelden ist es immer aus.</dd>
      <dt>Dort steht, dass der Browser Benachrichtigungen blockiert.</dt>
      <dd>Erlaube sie in den Einstellungen deines Handys oder Browsers für diese Seite.</dd>
      <dt>„Nicht stören“ an?</dt>
      <dd>Dann kommt die Nachricht oft ohne Ton. Schau in deine Mitteilungen.</dd>
      <dt>Der Bereich fehlt ganz?</dt>
      <dd>Gäste bekommen keine Nachrichten. Bist du Mitglied und siehst ihn trotzdem nicht, melde dich bei der Raidleitung.</dd>
    </dl>
    <p className="muted">Die Bilder der Website zeigen Beispieldaten. Teilen-Menü, Home-Bildschirm, PC-Bildschirm und Meldungen sind nachgezeichnet; je nach Gerät sieht es etwas anders aus.</p>
  </div>
}
