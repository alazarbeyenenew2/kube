import { Navigate, Route, Routes } from 'react-router-dom'
import { RequireAuth, useAuth } from './auth'
import { AppShell } from '../components/navigation/AppShell'
import { LandingPage } from '../pages/LandingPage'
import { AuthPage } from '../pages/auth/AuthPage'
import { DashboardPage } from '../pages/dashboard/DashboardPage'
import { RoadmapPage } from '../pages/roadmap/RoadmapPage'
import { LessonPage } from '../pages/learning/LessonPage'
import { ChallengePage } from '../pages/challenge/ChallengePage'
import { SandboxPage } from '../pages/learning/SandboxPage'
import { AdminPage } from '../pages/admin/AdminPage'
import { ProfilePage } from '../pages/dashboard/ProfilePage'

export function App() {
  const { user } = useAuth()
  const shell = (el: JSX.Element, admin = false) => (
    <RequireAuth admin={admin}>
      <AppShell>{el}</AppShell>
    </RequireAuth>
  )
  return (
    <Routes>
      <Route path="/" element={user ? <Navigate to="/dashboard" replace /> : <LandingPage />} />
      <Route path="/login" element={<AuthPage mode="login" />} />
      <Route path="/register" element={<AuthPage mode="register" />} />
      <Route path="/dashboard" element={shell(<DashboardPage />)} />
      <Route path="/roadmap" element={shell(<RoadmapPage />)} />
      <Route path="/lessons/:id" element={shell(<LessonPage />)} />
      <Route path="/challenges/:id" element={shell(<ChallengePage />)} />
      <Route path="/sandbox" element={shell(<SandboxPage />)} />
      <Route path="/profile" element={shell(<ProfilePage />)} />
      <Route path="/admin/*" element={shell(<AdminPage />, true)} />
      <Route path="*" element={<NotFound />} />
    </Routes>
  )
}

function NotFound() {
  return (
    <div className="grid min-h-full place-items-center p-8 text-center">
      <div>
        <p className="text-5xl font-bold text-ink-3">404</p>
        <p className="mt-2 text-ink-2">This page doesn't exist.</p>
        <a href="/" className="mt-4 inline-block text-accent underline">Go home</a>
      </div>
    </div>
  )
}
