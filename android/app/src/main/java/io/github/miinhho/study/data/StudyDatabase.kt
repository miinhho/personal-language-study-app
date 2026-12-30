package io.github.miinhho.study.data

import android.content.Context
import androidx.room.AutoMigration
import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

@Database(
    entities = [
        PracticeRow::class,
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
    ],
    version = 4,
    autoMigrations = [
        AutoMigration(from = 1, to = 2),
        AutoMigration(from = 2, to = 3),
        AutoMigration(from = 3, to = 4),
    ],
    exportSchema = true,
)
abstract class StudyDatabase : RoomDatabase() {
    internal abstract fun study(): StudyDao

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
