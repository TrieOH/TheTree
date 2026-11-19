import type { JSX } from '@solidjs/web';
import { Link } from '@tanstack/solid-router';
import { Show } from 'solid-js';

import { useTheme } from '@/shared/lib/theme';

export interface LogoProps extends JSX.HTMLAttributes<HTMLDivElement> {
  variant?: 'complete' | 'icon' | 'responsive';
  theme?: 'light' | 'dark' | 'default' | 'auto';
  priority?: boolean;
  imgClassName?: string;
  /** Makes the logo a link to the home page, the usual way back from any screen. */
  home?: boolean;
}

export default function Logo(props: LogoProps) {
  const variant = () => props.variant ?? 'responsive';
  const theme = () => props.theme ?? 'auto';
  const { isDark } = useTheme();

  const dark = () => {
    if (theme() === 'dark') return true;
    if (theme() === 'light' || theme() === 'default') return false;

    return isDark();
  };
  const source = (logoVariant: 'complete' | 'icon') => {
    if (theme() === 'default') return `/logo-${logoVariant}-default.svg`;
    return `/logo-${logoVariant}-${dark() ? 'dark' : 'light'}.svg`;
  };
  const image = (logoVariant: 'complete' | 'icon', className: string) => (
    <img
      src={source(logoVariant)}
      alt="Univents"
      width={logoVariant === 'complete' ? 560 : 519}
      height={logoVariant === 'complete' ? 663 : 504}
      loading={props.priority ? 'eager' : 'lazy'}
      fetchpriority={props.priority ? 'high' : 'auto'}
      class={`${className} ${props.imgClassName ?? ''}`}
    />
  );

  const wrapperClass = () =>
    `relative flex h-full w-full items-center justify-center ${props.class ?? ''}`;
  const images = (
    <>
      {variant() === 'responsive' && (
        <>
          {image('complete', 'hidden md:block')}
          {image('icon', 'block md:hidden')}
        </>
      )}
      {variant() === 'complete' && image('complete', 'block')}
      {variant() === 'icon' && image('icon', 'block')}
    </>
  );

  return (
    <Show
      when={props.home}
      fallback={
        <div {...props} class={wrapperClass()}>
          {images}
        </div>
      }
    >
      <Link
        to="/"
        search={{ as: 'guest' }}
        aria-label="Univents, ir para o início"
        class={`${wrapperClass()} rounded-md`}
      >
        {images}
      </Link>
    </Show>
  );
}
