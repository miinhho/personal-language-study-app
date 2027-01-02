package io.github.miinhho.study.data

import android.content.Context
import androidx.room.AutoMigration
import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.TypeConverter
import androidx.room.TypeConverters
import kotlinx.serialization.json.Json
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

class PlaybackConverters {
    @TypeConverter
    fun encode(lines: Set<Int>): String = Json.encodeToString(lines)

    @TypeConverter
    fun decode(value: String): Set<Int> = Json.decodeFromString(value)
}

@TypeConverters(PlaybackConverters::class)
@Database(
    entities = [
        PracticeRow::class,
        StudyRow::class,
        ProgressRow::class,
        WordRow::class,
        SourceRow::class,
        MemoryRow::class,
        FolderRow::class,
        MembershipRow::class,
        EventRow::class,
        OutboxRow::class,
        GenerationRow::class,
        SyncTargetRow::class,
        RestoreState::class,
        StreamCursor::class,
        BatchCursor::class,
        BatchChange::class,
        ArchivedBatch::class,
    ],
    version = 8,
    autoMigrations = [
        AutoMigration(from = 1, to = 2),
        AutoMigration(from = 2, to = 3),
        AutoMigration(from = 3, to = 4),
        AutoMigration(from = 4, to = 5),
        AutoMigration(from = 5, to = 6),
        AutoMigration(from = 6, to = 7),
        AutoMigration(from = 7, to = 8),
    ],
    exportSchema = true,
)
abstract class StudyDatabase : RoomDatabase() {
    internal abstract fun study(): StudyDao
    internal abstract fun batches(): BatchDao
}

@Module
@InstallIn(SingletonComponent::class)
object DatabaseModule {
    @Provides
    @Singleton
    fun database(@ApplicationContext context: Context): StudyDatabase =
        Room.databaseBuilder(context, StudyDatabase::class.java, "study.db")
            .build()
}
