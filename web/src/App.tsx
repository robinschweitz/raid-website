import { useEffect, useState } from 'react'
import { useSubmission } from './useSubmission'
import { AuthProvider, useAuth } from './auth'
import { Link, navigate, useRoute } from './router'
import { atLeast } from './types'
import { ResetPasswordPage } from './pages/ResetPassword'
import { LoginPage } from './pages/Login'
import { DashboardPage } from './pages/Dashboard'
import { RaidDetailPage } from './pages/RaidDetail'
import { PlayersPage } from './pages/Players'
import { PermissionsPage } from './pages/Permissions'
import { PlayerDetailPage } from './pages/PlayerDetail'
import { CharacterDetailPage } from './pages/CharacterDetail'
import { RosterPage } from './pages/Roster'
import { PollsPage } from './pages/Polls'
import { RaidSeriesPage } from './pages/RaidSeries'
import { RaidsPage } from './pages/Raids'
import { StatisticsPage } from './pages/Statistics'
import { PointsPage } from './pages/Points'
import { GuildCrest } from './components/GuildCrest'
import { NavIcon } from './components/NavIcon'
import { ReplacementRequestInbox } from './components/ReplacementRequestInbox'
import { LootCatalogPage } from './pages/LootCatalog'
import { RegistrationRequestsPage } from './pages/RegistrationRequests'
import { ChangelogPage } from './pages/Changelog'
import { AuditLogPage } from './pages/AuditLog'
import { WishlistPage } from './pages/Wishlist'
import { GearManagerPage } from './pages/GearManager'
import { PrivacyPage } from './pages/Privacy'
import { GuidePage } from './pages/Guide'
import { ShadowmournePage } from './pages/Shadowmourne'
import { AddonsPage } from './pages/Addons'
import { AccountSecurityPage } from './pages/AccountSecurity'
import { MFAReminderBanner } from './components/MFAReminderBanner'
import { CurrentRaidPage } from './pages/CurrentRaid'
import { appVersion } from './release'
import { ErrorMessage } from './components/ErrorMessage'
import { PWAInstall } from './components/PWAInstall'

// After signing in from the login link the address is still /login.
function RedirectHome() {
  useEffect(() => { navigate('/') }, [])
  return null
}

// The guide and its chapters: /anleitung and /anleitung/<chapter>.
const isGuide = (path: string) => path === '/anleitung' || path.startsWith('/anleitung/')

function Routes() {
  const path = useRoute()
  const { player } = useAuth()
  const parts = path.split('/').filter(Boolean)
  if (parts.length === 0) {
    return <DashboardPage />
  }
  if (parts[0] === 'login') return <RedirectHome />
  if (parts[0] === 'wishlist') return <WishlistPage />
  if (parts[0] === 'gear-manager' && player) return <GearManagerPage key={`${player.id}:${path}`} initialID={Number(parts[1])} />
  if (parts[0] === 'raids' && parts[1] === 'current') return <CurrentRaidPage />
  if (parts[0] === 'raids' && parts[1]) {
    return <RaidDetailPage raidID={Number(parts[1])} initialView={parts[2] === 'anmeldungen' ? 'signups' : undefined} />
  }
  if (parts[0] === 'raids') return <RaidsPage />
  if (parts[0] === 'players' && parts[1]) {
    return <PlayerDetailPage playerID={Number(parts[1])} initialView={parts[2] === 'konto' ? 'account' : undefined} />
  }
  if (parts[0] === 'players') {
    // The list is a staff page (FR-1.10); profiles stay open to everyone signed in.
    if (!player || !atLeast(player.role, 'RAIDASSISTENT')) return <p className="muted">Die Spielerliste ist der Raidleitung vorbehalten. Alle aktiven Spieler stehen unter <Link to="/punkte">EP-Stand</Link>; dort kommst du über die Namen zu den Profilen.</p>
    return <PlayersPage />
  }
  if (parts[0] === 'characters' && parts[1]) {
    return <CharacterDetailPage characterID={Number(parts[1])} />
  }
  if (parts[0] === 'roster') {
    return <RosterPage />
  }
  if (parts[0] === 'raid-series') return <RaidSeriesPage />
  if (parts[0] === 'berechtigungen') return player?.role === 'ADMIN' && !supportSession() ? <PermissionsPage /> : <p>Nur Admins können Berechtigungen verwalten.</p>
  if (parts[0] === 'statistics') return <StatisticsPage />
  if (parts[0] === 'punkte') return <PointsPage />
  if (parts[0] === 'loot-catalog') return <LootCatalogPage />
  if (parts[0] === 'polls') {
    return <PollsPage />
  }
  if (parts[0] === 'registration-requests') return <RegistrationRequestsPage />
  if (parts[0] === 'audit-log') return <AuditLogPage />
  if (parts[0] === 'changelog') return <ChangelogPage />
  if (parts[0] === 'datenschutz') return <PrivacyPage />
  if (parts[0] === 'anleitung') return <GuidePage chapter={parts[1]} />
  if (parts[0] === 'schattengram') return <ShadowmournePage />
  if (parts[0] === 'addons') return <AddonsPage addonID={parts[1]} />
  if (parts[0] === 'passwort-zuruecksetzen') return <ResetPasswordPage />
  if (parts[0] === 'kontosicherheit') return <AccountSecurityPage />
  return <p className="muted">Seite nicht gefunden.</p>
}

function Layout() {
  const path = useRoute()
  const { player, logout } = useAuth()
  const { pending, submit, isActive } = useSubmission()
  const [error, setError] = useState('')
  const signOut = () => submit(async () => {
    setError('')
    try {
      await logout()
    } catch {
      if (isActive()) setError('Abmelden fehlgeschlagen. Bitte erneut versuchen.')
    }
  })
  return (
    <div className="app">
      <a className="skip-link" href="#main-content" onClick={(event) => {
        event.preventDefault()
        document.getElementById('main-content')?.focus()
      }}>Zum Inhalt</a>
      <aside className="sidebar">
        <Link className="guild-brand" to="/"><GuildCrest /><span>Bratwurst<small>des Schicksals</small></span></Link>
        <p className="sidebar-caption">Gildenverwaltung</p>
        {/* The menu offers only pages the viewer can open: visitors get the public pages of FR-1.4,
            signed-in roles the pages their role reaches (DESIGN.md "Layout"). */}
        <nav aria-label="Hauptnavigation">
          <Link className={path === '/' ? 'nav-link active' : 'nav-link'} to="/"><NavIcon name="home" />&Uuml;bersicht</Link>
          {player && <Link className={path.startsWith('/raids') && path !== '/raids/current' ? 'nav-link active' : 'nav-link'} to="/raids"><NavIcon name="raids" />Raids</Link>}
          {player && <Link className={path === '/raids/current' ? 'nav-link active' : 'nav-link'} to="/raids/current"><NavIcon name="zap" />Aktueller Raid</Link>}
          <Link className={path === '/statistics' ? 'nav-link active' : 'nav-link'} to="/statistics"><NavIcon name="chart" />Statistiken</Link>
          <Link className={path === '/punkte' ? 'nav-link active' : 'nav-link'} to="/punkte"><NavIcon name="award" />EP-Stand</Link>
          {player && <Link className={path === '/polls' ? 'nav-link active' : 'nav-link'} to="/polls"><NavIcon name="polls" />Umfragen</Link>}
          {player && <Link className={path === '/loot-catalog' ? 'nav-link active' : 'nav-link'} to="/loot-catalog"><NavIcon name="loot" />Beute</Link>}
          {player && <Link className={path === '/schattengram' ? 'nav-link active' : 'nav-link'} to="/schattengram"><NavIcon name="sword" />Schattengram</Link>}
          {player && atLeast(player.role, 'MEMBER') && <Link className={path === '/wishlist' ? 'nav-link active' : 'nav-link'} to="/wishlist"><NavIcon name="heart" />Meine Wunschliste</Link>}
          {player && <Link className={path.startsWith('/gear-manager') ? 'nav-link active' : 'nav-link'} to="/gear-manager"><NavIcon name="loot" />BiS-Gear-Manager</Link>}
          <Link className={path.startsWith('/addons') ? 'nav-link active' : 'nav-link'} to="/addons"><NavIcon name="download" />Addons</Link>
          <Link className={isGuide(path) ? 'nav-link active' : 'nav-link'} to="/anleitung"><NavIcon name="info" />Anleitung</Link>
          {player && atLeast(player.role, 'RAIDASSISTENT') && <>
            <p className="sidebar-caption">Administration</p>
            <Link className={path.startsWith('/players') ? 'nav-link admin-nav active' : 'nav-link admin-nav'} to="/players"><NavIcon name="players" />Spieler</Link>
          </>}
          {player && atLeast(player.role, 'ADMIN') && <>
            {!supportSession() && <Link className={path === '/berechtigungen' ? 'nav-link admin-nav active' : 'nav-link admin-nav'} to="/berechtigungen"><NavIcon name="settings" />Berechtigungen</Link>}
            <Link className={path === '/roster' ? 'nav-link admin-nav active' : 'nav-link admin-nav'} to="/roster"><NavIcon name="settings" />Gildenkonfiguration</Link>
            <Link className={path === '/raid-series' ? 'nav-link admin-nav active' : 'nav-link admin-nav'} to="/raid-series"><NavIcon name="series" />Raidserien</Link>
            <Link className={path === '/registration-requests' ? 'nav-link admin-nav active' : 'nav-link admin-nav'} to="/registration-requests"><NavIcon name="players" />Registrierung</Link>
            <Link className={path === '/audit-log' ? 'nav-link admin-nav active' : 'nav-link admin-nav'} to="/audit-log"><NavIcon name="fileText" />Audit-Protokoll</Link>
          </>}
        </nav>
        <div className="sidebar-footer">
          <Link to="/datenschutz">Datenschutz</Link><br />{player ? <><Link to="/changelog">Version {appVersion}</Link>
          <span>Änderungen ansehen</span></> : <>Version {appVersion}</>}
        </div>
      </aside>
      <div className="main-shell">
      <header className="topbar">
        <span className="topbar-brand">Bratwurst des Schicksals <span className="muted">/ Raidverwaltung</span></span>
        <div className="user">{player ? <><Link to={`/players/${player.id}`}><NavIcon name="profile" />{player.name}</Link><span className="badge">{player.role}</span>
          <button disabled={pending} onClick={() => void signOut()}>{pending ? 'Abmelden…' : 'Abmelden'}</button></> : <Link to="/login">Anmelden</Link>}</div>
      </header>
      {path !== '/kontosicherheit' && <MFAReminderBanner isSignedIn={player !== null} adminID={player?.role === 'ADMIN' ? player.id : undefined} path={path} />}
      <PWAInstall />
      {player && !supportSession() && <ReplacementRequestInbox />}
      <main id="main-content" className={path === '/' ? undefined : 'secondary-page'} tabIndex={-1}>
        {error && <ErrorMessage>{error}</ErrorMessage>}
        <Routes />
      </main>
      </div>
      <nav className="mobile-nav" aria-label="Mobile Hauptnavigation">
        <Link className={path === '/' ? 'active' : ''} to="/"><NavIcon name="home" />&Uuml;bersicht</Link>
        {player && <Link className={path.startsWith('/raids') && path !== '/raids/current' ? 'active' : ''} to="/raids"><NavIcon name="raids" />Raids</Link>}
        {player && <Link className={path === '/raids/current' ? 'active' : ''} to="/raids/current"><NavIcon name="zap" />Aktuell</Link>}
        <Link className={path === '/statistics' ? 'active' : ''} to="/statistics"><NavIcon name="chart" />Statistik</Link>
        <Link className={path === '/punkte' ? 'active' : ''} to="/punkte"><NavIcon name="award" />EP</Link>
        {player && <Link className={path === '/polls' ? 'active' : ''} to="/polls"><NavIcon name="polls" />Umfragen</Link>}
        {player && <Link className={path === '/loot-catalog' ? 'active' : ''} to="/loot-catalog"><NavIcon name="loot" />Beute</Link>}
        {player && <Link className={path === '/schattengram' ? 'active' : ''} to="/schattengram"><NavIcon name="sword" />Schattengram</Link>}
        {player && atLeast(player.role, 'MEMBER') && <Link className={path === '/wishlist' ? 'active' : ''} to="/wishlist"><NavIcon name="heart" />Wunschliste</Link>}
        {player && atLeast(player.role, 'RAIDASSISTENT') && <Link className={path.startsWith('/players') ? 'active' : ''} to="/players"><NavIcon name="players" />Spieler</Link>}
        <Link className={isGuide(path) ? 'active' : ''} to="/anleitung"><NavIcon name="info" />Hilfe</Link>
        {player?.role === 'ADMIN' && !supportSession() && <Link className={path === '/berechtigungen' ? 'active' : ''} to="/berechtigungen"><NavIcon name="settings" />Berechtigungen</Link>}
      </nav>
    </div>
  )
}

function Gate() {
  const path = useRoute()
  const { player, loading, error, refresh } = useAuth()
  if (loading) {
    return (
      <div className="login-wrap">
        <p className="muted">Lade&hellip;</p>
      </div>
    )
  }
  if (error) {
    return (
      <div className="login-wrap">
        <div className="card login-card">
          <ErrorMessage>{error}</ErrorMessage>
          <button onClick={() => void refresh()}>Erneut versuchen</button>
        </div>
      </div>
    )
  }
  // The guide, the addons pages and the account-security page must be readable before an
  // account exists (ADR 083, ADR 085, ADR 092); so must the statistics and the EP standing (FR-1.4).
  if (!player && path !== '/' && !isGuide(path) && path !== '/kontosicherheit' && path !== '/addons' && !path.startsWith('/addons/') && path !== '/statistics' && path !== '/punkte' && path !== '/passwort-zuruecksetzen' && path !== '/datenschutz') {
    return <LoginPage />
  }
  return <Layout />
}

export default function App() {
  return (
    <AuthProvider>
      {supportSession() ? <><SupportBanner /><Gate /></> : <Gate />}
    </AuthProvider>
  )
}
import { SupportBanner } from './components/SupportView'
import { supportSession } from './supportSession'
