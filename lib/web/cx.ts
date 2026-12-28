// cx junta as classes, deixando de fora as que não valem agora.
export const cx = (...names: (string | false | null | undefined)[]): string => names.filter(Boolean).join(' ');
