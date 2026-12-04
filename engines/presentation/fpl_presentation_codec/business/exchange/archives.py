import io
import zipfile
from pathlib import PurePosixPath
from fpl_presentation_codec.business.project_errors import PresentationError
MAX_BYTES = 100 * 1024 * 1024

def checked_archive(content: bytes) -> zipfile.ZipFile:
    try:
        archive = zipfile.ZipFile(io.BytesIO(content))
        items = archive.infolist()
        if len(items) > 5000 or sum((item.file_size for item in items)) > MAX_BYTES:
            raise PresentationError('文稿解包后不能超过 100 MiB 或 5000 个文件', 413, 'import_too_large')
        seen = set()
        for item in items:
            path = PurePosixPath(item.filename)
            if path.is_absolute() or '..' in path.parts or '\\' in item.filename or (item.filename in seen) or item.flag_bits & 1 or (item.external_attr >> 16 & 61440 == 40960):
                raise PresentationError('文稿包包含无效或重复路径', 422, 'invalid_package')
            seen.add(item.filename)
        return archive
    except (zipfile.BadZipFile, OSError, ValueError) as exc:
        raise PresentationError('文稿不是有效的 ZIP 文件', 422, 'invalid_package') from exc
