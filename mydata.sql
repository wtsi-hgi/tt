-- MySQL dump 10.13  Distrib 8.0.46, for Linux (x86_64)
--
-- Host: hgi-admin-automation-test-db.internal.sanger.ac.uk    Database: hgi_admin_auto_dev_db_sb10
-- ------------------------------------------------------
-- Server version	8.4.11

/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;
/*!40101 SET @OLD_CHARACTER_SET_RESULTS=@@CHARACTER_SET_RESULTS */;
/*!40101 SET @OLD_COLLATION_CONNECTION=@@COLLATION_CONNECTION */;
/*!50503 SET NAMES utf8mb4 */;
/*!40103 SET @OLD_TIME_ZONE=@@TIME_ZONE */;
/*!40103 SET TIME_ZONE='+00:00' */;
/*!40014 SET @OLD_UNIQUE_CHECKS=@@UNIQUE_CHECKS, UNIQUE_CHECKS=0 */;
/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;
/*!40101 SET @OLD_SQL_MODE=@@SQL_MODE, SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;
/*!40111 SET @OLD_SQL_NOTES=@@SQL_NOTES, SQL_NOTES=0 */;

--
-- Table structure for table `subscribers`
--

DROP TABLE IF EXISTS `subscribers`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `subscribers` (
  `user_id` int unsigned NOT NULL,
  `thing_id` int unsigned NOT NULL,
  PRIMARY KEY (`user_id`,`thing_id`),
  KEY `user_id` (`user_id`),
  KEY `thing_id` (`thing_id`),
  CONSTRAINT `subscribers_ibfk_1` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE,
  CONSTRAINT `subscribers_ibfk_2` FOREIGN KEY (`thing_id`) REFERENCES `things` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `subscribers`
--

LOCK TABLES `subscribers` WRITE;
/*!40000 ALTER TABLE `subscribers` DISABLE KEYS */;
INSERT INTO `subscribers` VALUES (1,1),(2,2),(2,3),(2,4),(2,5),(2,6);
/*!40000 ALTER TABLE `subscribers` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `things`
--

DROP TABLE IF EXISTS `things`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `things` (
  `id` int unsigned NOT NULL AUTO_INCREMENT,
  `creator_id` int unsigned NOT NULL,
  `address` varchar(4096) NOT NULL,
  `type` enum('dir','file','irods','openstack','s3','resource') NOT NULL,
  `created` bigint NOT NULL,
  `description` varchar(4096) DEFAULT NULL,
  `reason` tinytext NOT NULL,
  `remove` bigint NOT NULL,
  `warned1` bigint DEFAULT NULL,
  `warned2` bigint DEFAULT NULL,
  `removed` tinyint(1) NOT NULL DEFAULT '0',
  `name` tinytext,
  `license` varchar(4096) DEFAULT NULL,
  `version` tinytext,
  `url` varchar(200) DEFAULT NULL,
  `download_method` varchar(200) DEFAULT NULL,
  `request_source` varchar(200) DEFAULT NULL,
  `creation_date` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `address` (`address`(170),`type`)
) ENGINE=InnoDB AUTO_INCREMENT=7 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `things`
--

LOCK TABLES `things` WRITE;
/*!40000 ALTER TABLE `things` DISABLE KEYS */;
INSERT INTO `things` VALUES (1,1,'address','resource',1795700959,'desc','reason',31622400,0,0,0,'ResourceName','MIT','2','example.com','command line','Jira',86400),(2,2,'place/file','file',1795701570,'desc of file','n/a!',1795824000,0,0,0,'File','n/a','26','URL','n/a','Jira',0),(3,2,'somewhere','dir',1795701677,'lots of files','you tell me ',1796342400,0,0,0,'Lots Of Files','n/a','1','n/a','n/a','Jira',0),(4,2,'irods','irods',1795701707,'irods','irods',1794355200,0,0,0,'irods','n/a','2','n/a','n/a','Jira',0),(5,2,'s3','s3',1795701756,'s3','reason',1795824000,0,0,0,'my s3 bucket','n/a','1','n/a','n/a','Jira',0),(6,2,'place','openstack',1795701817,'openstack','n/a',1795737600,0,0,0,'openstack ','n/a','5','n/a','','Jira',0);
/*!40000 ALTER TABLE `things` ENABLE KEYS */;
UNLOCK TABLES;

--
-- Table structure for table `users`
--

DROP TABLE IF EXISTS `users`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `users` (
  `id` int unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(256) NOT NULL,
  `email` varchar(254) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `name` (`name`),
  UNIQUE KEY `email` (`email`)
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

--
-- Dumping data for table `users`
--

LOCK TABLES `users` WRITE;
/*!40000 ALTER TABLE `users` DISABLE KEYS */;
INSERT INTO `users` VALUES (1,'user1','user1@example.com'),(2,'af35','af35@sanger.ac.uk');
/*!40000 ALTER TABLE `users` ENABLE KEYS */;
UNLOCK TABLES;
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

-- Dump completed on 2026-11-26 14:05:19
