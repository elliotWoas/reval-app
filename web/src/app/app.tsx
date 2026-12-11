import { useEffect, useState } from "react";
import { createBrowserRouter, Navigate, RouterProvider } from "react-router";
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Toaster } from "sonner";
import { KeyRound, LogIn, Send } from "lucide-react";
import { ApiError } from "@/api/client";
import { useMe } from "@/api/hooks";
import { EmptyState, ErrorState } from "@/components/states";
import { Button } from "@/components/ui/button";
import { TodayPage } from "@/features/today/today-page";
import { I18nProvider, useI18n } from "@/i18n";
import { openTelegramLink, ready } from "@/lib/telegram";
import { Shell } from "./shell";
import { TeamProvider } from "./team";
import { ThemeProvider, useTheme } from "./theme";

/** Authentication failures anywhere switch the whole app to the sign-in screen. */
let onAuthError: (e: ApiError) => void = () => {};
const authWatch = (e: unknown) => {
  if (e instanceof ApiError && e.isAuth) onAuthError(e);
};

const queryClient = new QueryClient({
  queryCache: new QueryCache({ onError: authWatch }),
  mutationCache: new MutationCache({ onError: authWatch }),
  defaultOptions: {
    queries: {
      staleTime: 20_000,
      retry: (n, e) => !(e instanceof ApiError && e.status >= 400 && e.status < 500) && n < 2,
      refetchOnWindowFocus: true,
    },
    mutations: { retry: false },
  },
});

const router = createBrowserRouter([
  {
    element: <Shell />,
    children: [
      { path: "/", element: <TodayPage /> },
      // secondary screens load on first visit
      { path: "/board", lazy: async () => ({ Component: (await import("@/features/board/board-page")).BoardPage }) },
      { path: "/board/week", lazy: async () => ({ Component: (await import("@/features/board/week-board-page")).WeekBoardPage }) },
      { path: "/history", lazy: async () => ({ Component: (await import("@/features/history/history-page")).HistoryPage }) },
      { path: "/reports", lazy: async () => ({ Component: (await import("@/features/reports/reports-page")).ReportsPage }) },
      { path: "/team", lazy: async () => ({ Component: (await import("@/features/team/team-page")).TeamPage }) },
      { path: "/me", lazy: async () => ({ Component: (await import("@/features/profile/profile-page")).ProfilePage }) },
      { path: "/me/leaves", lazy: async () => ({ Component: (await import("@/features/profile/leaves-page")).LeavesPage }) },
      { path: "*", element: <Navigate to="/" replace /> },
    ],
  },
]);

function Splash() {
  return (
    <div className="grid min-h-dvh place-items-center" role="status">
      <div className="size-10 animate-pulse rounded-2xl bg-accent/80" />
    </div>
  );
}

function Centered({ children }: { children: React.ReactNode }) {
  return <div className="pt-safe mx-auto grid min-h-dvh max-w-sm place-items-center px-4">{children}</div>;
}

function Gate() {
  const { t } = useI18n();
  const me = useMe();
  const [authError, setAuthError] = useState<ApiError | null>(null);
  useEffect(() => {
    onAuthError = setAuthError;
  }, []);

  const auth = authError ?? (me.error instanceof ApiError && me.error.isAuth ? me.error : null);
  if (auth) {
    const expired = auth.code === "auth_expired";
    return (
      <Centered>
        <EmptyState
          icon={<KeyRound />}
          title={expired ? t("auth.expired.title") : t("auth.title")}
          body={expired ? t("auth.expired.body") : t("auth.body")}
        />
      </Centered>
    );
  }
  if (me.isPending) return <Splash />;
  if (me.isError)
    return (
      <Centered>
        <ErrorState error={me.error} onRetry={() => me.refetch()} />
      </Centered>
    );
  if (me.data.teams.length === 0)
    return (
      <Centered>
        <EmptyState
          icon={<LogIn />}
          title={t("noteam.title")}
          body={t("noteam.body")}
          action={
            <div className="flex flex-col gap-2">
              {me.data.botUsername && (
                <Button onClick={() => openTelegramLink(`https://t.me/${me.data.botUsername}?start=`)}>
                  <Send />
                  {t("noteam.open")}
                </Button>
              )}
              <Button variant="ghost" loading={me.isFetching} onClick={() => me.refetch()}>
                {t("noteam.refresh")}
              </Button>
            </div>
          }
        />
      </Centered>
    );
  return (
    <TeamProvider me={me.data}>
      <RouterProvider router={router} />
    </TeamProvider>
  );
}

function Toasts() {
  const { resolved } = useTheme();
  const { dir } = useI18n();
  return (
    <Toaster
      theme={resolved}
      dir={dir}
      position="top-center"
      offset={{ top: "calc(env(safe-area-inset-top) + 12px)" }}
      toastOptions={{ className: "!rounded-2xl !border !border-border !bg-surface !text-foreground !font-sans !shadow-float" }}
    />
  );
}

export function App() {
  useEffect(() => ready(), []);
  return (
    <QueryClientProvider client={queryClient}>
      <I18nProvider>
        <ThemeProvider>
          <Gate />
          <Toasts />
        </ThemeProvider>
      </I18nProvider>
    </QueryClientProvider>
  );
}
