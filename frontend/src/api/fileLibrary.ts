import { request, ApiResponse, PageResponse } from './request'

export interface FileLibraryItem {
  id: string
  file_name: string
  object_name: string
  file_size: number
  bucket_name: string
  created_at: string
}

export const fileLibraryApi = {
  upload(file: File, onUploadProgress?: (progressEvent: { loaded: number; total?: number; progress?: number }) => void): Promise<ApiResponse<FileLibraryItem>> {
    const formData = new FormData()
    formData.append('file', file)
    return request.post('/files/upload', formData, {
      timeout: 600000,
      onUploadProgress: onUploadProgress
        ? (progressEvent: any) => {
            const progress = progressEvent.total
              ? Math.round((progressEvent.loaded * 100) / progressEvent.total)
              : 0
            onUploadProgress({ loaded: progressEvent.loaded, total: progressEvent.total, progress })
          }
        : undefined,
    })
  },

  list(params: {
    page?: number
    page_size?: number
    keyword?: string
  }): Promise<PageResponse<FileLibraryItem>> {
    return request.get('/files', { params })
  },

  delete(id: string): Promise<ApiResponse<null>> {
    return request.delete(`/files/${id}`)
  },

  pushToDevice(
    id: string,
    deviceId: string,
    remotePath?: string
  ): Promise<ApiResponse<any>> {
    return request.post(`/files/${id}/push`, {
      device_id: deviceId,
      remote_path: remotePath || '/sdcard/Download/',
    })
  },
}
