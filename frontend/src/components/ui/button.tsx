import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "cn"
import { Slot } from "radix-ui"

// Botões no padrão do macOS: 28 px de altura, raio de 6 px, texto de 13 px.
// "default" é o botão de destaque (azul do sistema); "outline" é o botão comum
// (fundo claro, borda fina e sombra leve); "ghost" é o botão de barra de ferramentas.
const buttonVariants = cva(
  "group/button inline-flex shrink-0 items-center justify-center rounded-md border border-transparent bg-clip-padding text-[13px] font-medium whitespace-nowrap transition-[background-color,box-shadow,color,filter] duration-150 outline-none select-none focus-visible:ring-[3px] focus-visible:ring-ring/45 active:brightness-[0.92] disabled:pointer-events-none disabled:opacity-45 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-[15px]",
  {
    variants: {
      variant: {
        default:
          "bg-primary text-primary-foreground shadow-[0_0.5px_1px_rgb(0_0_0/0.2),inset_0_0.5px_0_rgb(255_255_255/0.25)] hover:brightness-[1.06]",
        outline:
          "bg-background text-foreground shadow-xs hover:bg-[color-mix(in_srgb,var(--background),var(--foreground)_4%)] dark:bg-[#3a3a3c] dark:hover:bg-[#444446] aria-expanded:bg-muted",
        secondary:
          "bg-secondary text-secondary-foreground hover:bg-[color-mix(in_srgb,var(--secondary),var(--foreground)_6%)] aria-expanded:bg-secondary",
        ghost:
          "text-foreground/80 hover:bg-accent hover:text-foreground aria-expanded:bg-accent",
        destructive:
          "bg-destructive text-white shadow-[0_0.5px_1px_rgb(0_0_0/0.2)] hover:brightness-[1.06] focus-visible:ring-destructive/40",
        link: "text-primary underline-offset-4 hover:underline",
      },
      size: {
        default: "h-7 gap-1.5 px-3",
        xs: "h-5 gap-1 rounded-[5px] px-2 text-[11px] [&_svg:not([class*='size-'])]:size-3",
        sm: "h-6 gap-1 rounded-[5px] px-2.5 text-[12px] [&_svg:not([class*='size-'])]:size-3.5",
        lg: "h-8 gap-1.5 px-4",
        icon: "size-7",
        "icon-xs": "size-5 rounded-[5px] [&_svg:not([class*='size-'])]:size-3",
        "icon-sm": "size-6 rounded-[5px]",
        "icon-lg": "size-8",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  }
)

function Button({
  className,
  variant = "default",
  size = "default",
  asChild = false,
  ...props
}: React.ComponentProps<"button"> &
  VariantProps<typeof buttonVariants> & {
    asChild?: boolean
  }) {
  const Comp = asChild ? Slot.Root : "button"

  return (
    <Comp
      data-slot="button"
      data-variant={variant}
      data-size={size}
      className={cn(buttonVariants({ variant, size, className }))}
      {...props}
    />
  )
}

export { Button, buttonVariants }
