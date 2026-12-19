export type DisplayIdentity = 'nickname' | 'real_name';

export type ProfileAccount = {
  email: string;
  is_verified: boolean;
  nickname: string | null;
  real_name: string | null;
  display_identity: DisplayIdentity;
  share_approximate_location: boolean;
};

export type ProfileDraft = {
  nickname: string;
  realName: string;
  displayIdentity: DisplayIdentity;
  shareApproximateLocation: boolean;
};

export type ProfileUpdate = {
  nickname: string;
  real_name?: string;
  display_identity: DisplayIdentity;
  home_campus: 'donghoa';
  share_approximate_location: boolean;
};

export function validateProfileDraft(draft: ProfileDraft): string | null {
  if (!draft.nickname.trim() || [...draft.nickname].length > 50 || draft.nickname.includes('\0')) {
    return 'Nhập nickname từ 1 đến 50 ký tự.';
  }
  if (draft.displayIdentity === 'real_name' && (
    !draft.realName.trim() || [...draft.realName].length > 100 || draft.realName.includes('\0')
  )) {
    return 'Nhập tên thật từ 1 đến 100 ký tự.';
  }
  return null;
}

export function profileUpdate(draft: ProfileDraft): ProfileUpdate {
  return {
    nickname: draft.nickname,
    display_identity: draft.displayIdentity,
    home_campus: 'donghoa',
    share_approximate_location: draft.shareApproximateLocation,
    ...(draft.displayIdentity === 'real_name' ? { real_name: draft.realName } : {}),
  };
}

export function displayInitials(name: string): string {
  return name.trim().split(/\s+/).slice(0, 2).map((word) => [...word][0]?.toLocaleUpperCase('vi-VN')).join('') || '?';
}
