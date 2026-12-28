import type { ReactNode } from 'react';

// Ícones em SVG embutido: sem fonte de ícones para baixar e herdam a cor do texto. O
// traço é quase sempre o mesmo, para ficarem visualmente coerentes.
const icon = (drawing: ReactNode, size = 'size-4', stroke = 1.75) => function Icon() {
  return (
    <svg
      className={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={stroke} strokeLinecap="round"
      strokeLinejoin="round" aria-hidden="true"
    >
      {drawing}
    </svg>
  );
};

export const IconHome = icon(<>
  <path d="M3 10.5 12 3l9 7.5" />
  <path d="M5 9.5V21h14V9.5" />
  <path d="M9.5 21v-6h5v6" />
</>);
export const IconFolder = icon(<path d="M3 7a2 2 0 0 1 2-2h4l2 2.5h8a2 2 0 0 1 2 2V18a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />);
export const IconUsers = icon(<>
  <circle cx="9" cy="8" r="3.2" />
  <path d="M3.5 20c0-3 2.5-5 5.5-5s5.5 2 5.5 5" />
  <path d="M16 5.5a3.2 3.2 0 0 1 0 6" />
  <path d="M17.5 15c2 .6 3.5 2.4 3.5 5" />
</>);
export const IconUser = icon(<>
  <circle cx="12" cy="8" r="3.5" />
  <path d="M5 20c0-3.3 3.1-5.5 7-5.5s7 2.2 7 5.5" />
</>);
export const IconBuilding = icon(<>
  <path d="M4 21V5a2 2 0 0 1 2-2h7a2 2 0 0 1 2 2v16" />
  <path d="M15 9h3a2 2 0 0 1 2 2v10" />
  <path d="M8 7h3M8 11h3M8 15h3" />
  <path d="M3 21h18" />
</>);
export const IconMenu = icon(<path d="M4 7h16M4 12h16M4 17h16" />);
export const IconCheck = icon(<path d="m5 12.5 4.5 4.5L19 7" />);
export const IconAlert = icon(<>
  <circle cx="12" cy="12" r="9" />
  <path d="M12 7.5v5.5M12 16.2v.3" />
</>);
export const IconInbox = icon(<>
  <path d="M3 13h5l1.5 3h5L16 13h5" />
  <path d="M5.5 5h13l2.5 8v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-5z" />
</>, 'size-8', 1.5);
export const IconPlus = icon(<path d="M12 5v14M5 12h14" />);
export const IconArrowLeft = icon(<path d="M19 12H5M11 6l-6 6 6 6" />);
export const IconTag = icon(<>
  <path d="M4 12V5a1 1 0 0 1 1-1h7l8 8-8 8z" />
  <circle cx="8" cy="8" r="1.2" />
</>);
export const IconCopy = icon(<>
  <rect x="9" y="9" width="11" height="11" rx="2" />
  <path d="M5 15V6a2 2 0 0 1 2-2h8" />
</>);
export const IconClipboard = icon(<>
  <rect x="5" y="5" width="14" height="16" rx="2" />
  <path d="M9 5V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v1" />
  <path d="M9 11h6M9 15h4" />
</>);
export const IconPlay = icon(<>
  <circle cx="12" cy="12" r="9" />
  <path d="M10 8.5l6 3.5-6 3.5z" />
</>);
export const IconBug = icon(<>
  <rect x="8" y="7" width="8" height="12" rx="4" />
  <path d="M8 11H4M20 11h-4M8 16H4.5M20 16h-3.5M9.5 7 8 4.5M14.5 7 16 4.5" />
</>);
export const IconChart = icon(<path d="M4 20V10M10 20V4M16 20v-7M22 20H2" />);
export const IconGrid = icon(<>
  <rect x="4" y="4" width="7" height="7" rx="1.5" />
  <rect x="13" y="4" width="7" height="7" rx="1.5" />
  <rect x="4" y="13" width="7" height="7" rx="1.5" />
  <rect x="13" y="13" width="7" height="7" rx="1.5" />
</>);
export const IconSliders = icon(<>
  <path d="M4 7h10M18 7h2M4 17h4M12 17h8" />
  <circle cx="16" cy="7" r="2" />
  <circle cx="10" cy="17" r="2" />
</>);
export const IconKey = icon(<>
  <circle cx="8" cy="15" r="4" />
  <path d="M11 12 20 3M16 7l3 3M14 9l2 2" />
</>);
export const IconSparkles = icon(<>
  <path d="M11 4 12.8 9.2 18 11l-5.2 1.8L11 18l-1.8-5.2L4 11l5.2-1.8Z" />
  <path d="M19 3v4M17 5h4M19 17v4M17 19h4" />
</>);
export const IconBook = icon(<>
  <path d="M12 6.5C10.5 5 8 4.5 4 4.5v13c4 0 6.5.5 8 2 1.5-1.5 4-2 8-2v-13c-4 0-6.5.5-8 2Z" />
  <path d="M12 6.5v13" />
</>);
export const IconChevron = icon(<path d="m9 6 6 6-6 6" />, 'size-3.5', 2);
export const IconShield = icon(<>
  <path d="M12 3.5 5 6v5.5c0 4.3 2.9 7.4 7 9 4.1-1.6 7-4.7 7-9V6Z" />
  <path d="m9 12 2.2 2.2L15 10.4" />
</>);
