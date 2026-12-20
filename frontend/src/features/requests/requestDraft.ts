export const categories = [
  { value: 'borrow_item', label: 'Mượn đồ' },
  { value: 'directions', label: 'Chỉ đường' },
  { value: 'small_task', label: 'Việc nhỏ' },
] as const;

export type Category = (typeof categories)[number]['value'];

export type CreateRequest = {
  title: string;
  description: string;
  category: Category;
  estimated_minutes?: number;
  location: { location_id: number; meeting_details: string };
};

export type RequestDraft = {
  title: string;
  description: string;
  category: Category;
  minutes: string;
  locationId: number | null;
  meetingDetails: string;
};

export const cleanRequestText = (value: string) => value.replace(/\r\n?/g, '\n').replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '').normalize('NFC');

export function validChatText(text: string) {
  return /\P{White_Space}/u.test(text) && [...text].length <= 2000 && !text.includes('\0');
}

export function prepareRequest(draft: RequestDraft): { body: CreateRequest } | { error: string } {
  const title = cleanRequestText(draft.title);
  const description = cleanRequestText(draft.description);
  const meetingDetails = cleanRequestText(draft.meetingDetails);
  const minutes = draft.minutes.trim();
  const estimatedMinutes = minutes ? Number(minutes) : undefined;

  if (!title || [...title].length > 150 || title.includes('\0')) return { error: 'Nhập tiêu đề từ 1 đến 150 ký tự.' };
  if ([...description].length > 2000 || description.includes('\0')) return { error: 'Mô tả tối đa 2.000 ký tự.' };
  if (draft.locationId === null) return { error: 'Chọn địa điểm hỗ trợ ở Đông Hòa.' };
  if (!meetingDetails || [...meetingDetails].length > 300 || meetingDetails.includes('\0')) {
    return { error: 'Nhập hướng dẫn gặp từ 1 đến 300 ký tự.' };
  }
  if (estimatedMinutes !== undefined && (!/^\d+$/.test(minutes) || estimatedMinutes < 1 || estimatedMinutes > 1440)) {
    return { error: 'Nhập thời gian dự kiến từ 1 đến 1.440 phút.' };
  }

  return {
    body: {
      title,
      description,
      category: draft.category,
      ...(estimatedMinutes === undefined ? {} : { estimated_minutes: estimatedMinutes }),
      location: { location_id: draft.locationId, meeting_details: meetingDetails },
    },
  };
}

export function createSubmission(body: CreateRequest, previous?: { signature: string; key: string }) {
  const signature = JSON.stringify({ ...body, estimated_minutes: body.estimated_minutes ?? 10 });
  return getSubmission(signature, previous);
}

export function getSubmission(signature: string, previous?: { signature: string; key: string }) {
  if (previous?.signature === signature) return previous;

  // The server scopes a key to the signed-in actor. This value distinguishes submissions in that scope.
  const random = Array.from({ length: 4 }, () => Math.floor(Math.random() * 2 ** 32).toString(16).padStart(8, '0'));
  return { signature, key: random.join('') };
}
