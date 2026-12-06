# Keep kotlinx.serialization serializers
-keepattributes *Annotation*, InnerClasses
-dontnote kotlinx.serialization.AnnotationsKt
-keepclassmembers class kotlinx.serialization.json.** {
    *** Companion;
}
-keepclasseswithmembers class kotlinx.serialization.json.** {
    kotlinx.serialization.KSerializer serializer(...);
}
-keep,includedescriptorclasses class com.wol.rouse.data.**$$serializer { *; }
-keepclassmembers class com.wol.rouse.data.** {
    *** Companion;
}
-keepclasseswithmembers class com.wol.rouse.data.** {
    kotlinx.serialization.KSerializer serializer(...);
}
