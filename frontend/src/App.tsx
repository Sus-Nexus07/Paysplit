import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { AuthProvider } from './auth/AuthContext'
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
import { TransactionsPage } from './pages/transactions/TransactionsPage'
import { WalletDetailPage } from './pages/wallets/WalletDetailPage'
import { WalletsPage } from './pages/wallets/WalletsPage'
import { AdminRoute, ProtectedRoute, PublicOnlyRoute, UnverifiedRoute } from './routes/guards'

export function App() {
  return (
    <AuthProvider>
      <ToastProvider>
        <BrowserRouter>
          <Routes>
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
              <Route path="/receipts/:id" element={<ReceiptPage />} />
              <Route path="/notifications" element={<NotificationsPage />} />
              <Route path="/settings" element={<SettingsPage />} />

              <Route element={<AdminRoute />}>
                <Route path="/admin" element={<AdminPage />} />
                <Route path="/admin/users/:id" element={<AdminUserDetailPage />} />
              </Route>
            </Route>

            <Route path="*" element={<Navigate to="/dashboard" replace />} />
          </Routes>
        </BrowserRouter>
      </ToastProvider>
    </AuthProvider>
  )
}

export default App
