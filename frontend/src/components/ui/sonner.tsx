import { useTheme } from "next-themes"
import { Toaster as Sonner, type ToasterProps } from "sonner"
import { CircleCheckIcon, InfoIcon, TriangleAlertIcon, OctagonXIcon, Loader2Icon } from "lucide-react"

const Toaster = ({ ...props }: ToasterProps) => {
  const { theme = "system" } = useTheme()

  return (
    <Sonner
      theme={theme as ToasterProps["theme"]}
      className="toaster group"
      icons={{
        success: (
          <CircleCheckIcon className="size-4" />
        ),
        info: (
          <InfoIcon className="size-4" />
        ),
        warning: (
          <TriangleAlertIcon className="size-4" />
        ),
        error: (
          <OctagonXIcon className="size-4" />
        ),
        loading: (
          <Loader2Icon className="size-4 animate-spin" />
        ),
      }}
      style={
        {
          "--normal-bg": "var(--popover)",
          "--normal-text": "var(--popover-foreground)",
          "--normal-border": "var(--border)",
          "--border-radius": "12px",
        } as React.CSSProperties
      }
      toastOptions={{
        classNames: {
          // Como as notificações do macOS: vidro, cantos de 12 px e sombra suave.
          toast:
            "cn-toast !bg-popover/85 !backdrop-blur-xl !text-[13px] !shadow-[0_8px_30px_rgb(0_0_0/0.18),0_0_0_0.5px_rgb(0_0_0/0.1)] dark:!shadow-[0_8px_30px_rgb(0_0_0/0.5),0_0_0_0.5px_rgb(255_255_255/0.12)]",
        },
      }}
      {...props}
    />
  )
}

export { Toaster }
