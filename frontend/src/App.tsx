import { lazy, Suspense } from 'react'
import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom'
import { AuthProvider } from './auth/AuthContext'
import { ErrorBoundary } from './components/ui/ErrorBoundary'
import { ToastProvider } from './components/ui/Toast'
import { AdminPage } from './pages/admin/AdminPage'
import { AdminUserDetailPage } from './pages/admin/AdminUserDetailPage'
import { BeneficiariesPage } from './pages/beneficiaries/BeneficiariesPage'
import { BeneficiaryDetailPage } from './pages/beneficiaries/BeneficiaryDetailPage'
import { DashboardPage } from './pages/DashboardPage'
import { ForgotPasswordPage } from './pages/auth/ForgotPasswordPage'
import { ResetPasswordPage } from './pages/auth/ResetPasswordPage'
import { SignInPage } from './pages/auth/SignInPage'
import { SignUpPage } from './pages/auth/SignUpPage'
import { VerifyEmailPage } from './pages/auth/VerifyEmailPage'
import { NotificationsPage } from './pages/notifications/NotificationsPage'
import { KycStatusPage } from './pages/onboarding/KycStatusPage'
import { OnboardingProfilePage } from './pages/onboarding/OnboardingProfilePage'
import { SalaryAccountPage } from './pages/onboarding/SalaryAccountPage'
import { SplitRuleFormPage } from './pages/rules/SplitRuleFormPage'
import { SplitRulesPage } from './pages/rules/SplitRulesPage'
import { SettingsPage } from './pages/settings/SettingsPage'
import { SplitExecutionDetailPage } from './pages/splits/SplitExecutionDetailPage'
import { SplitsPage } from './pages/splits/SplitsPage'
import { ReceiptPage } from './pages/transactions/ReceiptPage'
import { StatementPage } from './pages/transactions/StatementPage'
import { TransactionsPage } from './pages/transactions/TransactionsPage'
import { WalletDetailPage } from './pages/wallets/WalletDetailPage'
import { WalletsPage } from './pages/wallets/WalletsPage'
import { AdminRoute, ProtectedRoute, PublicOnlyRoute, UnverifiedRoute } from './routes/guards'

const LandingPage = lazy(() => import('./pages/LandingPage'))
const AboutPage = lazy(() => import('./pages/public/AboutPage').then((m) => ({ default: m.AboutPage })))
const BlogPage = lazy(() => import('./pages/public/BlogPage').then((m) => ({ default: m.BlogPage })))
const ContactPage = lazy(() => import('./pages/public/ContactPage').then((m) => ({ default: m.ContactPage })))

function RouteErrorShell() {
  const location = useLocation()
  return (
    <ErrorBoundary scope="route" resetKey={location.pathname}>
      <Outlet />
    </ErrorBoundary>
  )
}

export function App() {
  return (
    <ErrorBoundary scope="app">
      <AuthProvider>
        <ToastProvider>
          <BrowserRouter>
            <Routes>
              <Route element={<RouteErrorShell />}>
                <Route
                  path="/"
                  element={
                    <Suspense fallback={<div role="status" aria-live="polite" style={{ padding: '2rem' }}>Loading...</div>}>
                      <LandingPage />
                    </Suspense>
                  }
                />
                <Route
                  path="/about"
                  element={
                    <Suspense fallback={<div role="status" aria-live="polite" style={{ padding: '2rem' }}>Loading...</div>}>
                      <AboutPage />
                    </Suspense>
                  }
                />
                <Route
                  path="/blog"
                  element={
                    <Suspense fallback={<div role="status" aria-live="polite" style={{ padding: '2rem' }}>Loading...</div>}>
                      <BlogPage />
                    </Suspense>
                  }
                />
                <Route
                  path="/contact"
                  element={
                    <Suspense fallback={<div role="status" aria-live="polite" style={{ padding: '2rem' }}>Loading...</div>}>
                      <ContactPage />
                    </Suspense>
                  }
                />
            <Route element={<PublicOnlyRoute />}>
              <Route path="/signin" element={<SignInPage />} />
              <Route path="/signup" element={<SignUpPage />} />
              <Route path="/forgot-password" element={<ForgotPasswordPage />} />
            </Route>

            <Route element={<UnverifiedRoute />}>
              <Route path="/verify-email" element={<VerifyEmailPage />} />
            </Route>

            <Route path="/reset-password" element={<ResetPasswordPage />} />

            <Route element={<ProtectedRoute />}>
              <Route path="/dashboard" element={<DashboardPage />} />
              <Route path="/onboarding/profile" element={<OnboardingProfilePage />} />
              <Route path="/onboarding/kyc" element={<KycStatusPage />} />
              <Route path="/onboarding/salary-account" element={<SalaryAccountPage />} />
              <Route path="/wallets" element={<WalletsPage />} />
              <Route path="/wallets/:id" element={<WalletDetailPage />} />
              <Route path="/beneficiaries" element={<BeneficiariesPage />} />
              <Route path="/beneficiaries/:id" element={<BeneficiaryDetailPage />} />
              <Route path="/rules" element={<SplitRulesPage />} />
              <Route path="/rules/new" element={<SplitRuleFormPage />} />
              <Route path="/rules/:id" element={<SplitRuleFormPage />} />
              <Route path="/splits" element={<SplitsPage />} />
              <Route path="/splits/:id" element={<SplitExecutionDetailPage />} />
              <Route path="/transactions" element={<TransactionsPage />} />
              <Route path="/statement" element={<StatementPage />} />
              <Route path="/receipts/:id" element={<ReceiptPage />} />
              <Route path="/notifications" element={<NotificationsPage />} />
              <Route path="/settings" element={<SettingsPage />} />

              <Route element={<AdminRoute />}>
                <Route path="/admin" element={<AdminPage />} />
                <Route path="/admin/users/:id" element={<AdminUserDetailPage />} />
              </Route>
            </Route>

              <Route path="*" element={<Navigate to="/dashboard" replace />} />
              </Route>
            </Routes>
          </BrowserRouter>
        </ToastProvider>
      </AuthProvider>
    </ErrorBoundary>
  )
}

export default App
